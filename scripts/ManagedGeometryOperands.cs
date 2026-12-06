using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using Mono.Cecil;
using Mono.Cecil.Cil;

public static class ManagedGeometryOperands
{
    public sealed class Edit
    {
        public readonly string Method, Before;
        public readonly int Index;
        public readonly double After;

        public Edit(string method, int index, string before, double after)
        {
            Method = method;
            Index = index;
            Before = before;
            After = after;
        }
    }

    public sealed class FloatArrayEdit
    {
        public readonly string Owner, TargetField;
        public readonly float[] Before, After;

        public FloatArrayEdit(string owner, string targetField, float[] before, float[] after)
        {
            Owner = owner;
            TargetField = targetField;
            Before = before;
            After = after;
        }
    }

    // Keep instruction and field sizes, branch targets and metadata tokens.
    public static void Retarget(string source, string target, IEnumerable<Edit> edits, IEnumerable<FloatArrayEdit> arrays,
        float uiScale)
    {
        byte[] image = File.ReadAllBytes(source);
        var plans = edits.GroupBy(edit => edit.Method).ToDictionary(group => group.Key);
        using (var assembly = AssemblyDefinition.ReadAssembly(source))
        {
            var found = new HashSet<string>();
            foreach (var method in Types(assembly.MainModule.Types).SelectMany(type => type.Methods))
            {
                IGrouping<string, Edit> plan;
                if (!plans.TryGetValue(method.FullName, out plan)) continue;
                if (!method.HasBody || !found.Add(method.FullName))
                    throw new InvalidDataException("Expected one method body for " + method.FullName);

                int offset = CodeOffset(image, method.RVA);
                var offsets = new HashSet<int>();
                foreach (var edit in plan)
                {
                    var instruction = method.Body.Instructions[edit.Index];
                    var literal = instruction.OpCode.Name + " " + Format(instruction.Operand);
                    if (literal != edit.Before || !offsets.Add(instruction.Offset))
                        throw new InvalidDataException(String.Format(
                            "{0} at instruction {1}: expected {2}, found {3}",
                            method.FullName, edit.Index, edit.Before, literal));
                    Patch(image, offset + instruction.Offset, instruction, edit.After);
                }
            }
            if (found.Count != plans.Count)
                throw new InvalidDataException("Missing methods: " + String.Join(", ", plans.Keys.Except(found)));
            foreach (var edit in arrays)
                PatchArray(image, assembly.MainModule, edit);
            if (uiScale > 0)
            {
                PatchTableDivider(image, assembly.MainModule, uiScale);
                PatchFamilyTreePadding(image, assembly.MainModule, 5f * uiScale);
                RestoreAutomaticTooltipPlacement(image, assembly.MainModule);
                RestoreExplicitTooltipPlacement(image, assembly.MainModule);
                UseScaledThumbnailSizeSetter(image, assembly.MainModule, uiScale);
                PreserveCatalogThumbnailRequest(image, assembly.MainModule);
            }
        }
        File.WriteAllBytes(target, image);
    }

    private static void RestoreAutomaticTooltipPlacement(byte[] image, ModuleDefinition module)
    {
        var type = module.GetType("Sims3.UI.TooltipManager");
        var simulate = type.Methods.Single(method => method.Name == "Simulate");
        var stockPlacement = type.Methods.Single(method => method.Name == "CalculateTooltipPosition");
        var call = simulate.Body.Instructions.Single(instruction =>
            instruction.OpCode == OpCodes.Call && instruction.Operand is MethodReference &&
            (((MethodReference)instruction.Operand).Name == stockPlacement.Name ||
             ((MethodReference)instruction.Operand).Name == "CalculateAutomaticTooltipPosition"));
        var target = (MethodReference)call.Operand;
        if (target.FullName == stockPlacement.FullName)
            return;

        var owner = call.Previous;
        if (target.DeclaringType.FullName != type.FullName || target.Parameters.Count != 2 ||
            owner.OpCode != OpCodes.Ldloc_S || ((VariableDefinition)owner.Operand).Index != 9 ||
            owner.Offset + owner.GetSize() != call.Offset)
            throw new InvalidDataException("Unexpected arguments to automatic tooltip placement");

        // The extra owner argument served the HD placement heuristic. Keep branch offsets intact.
        int body = CodeOffset(image, simulate.RVA);
        Replace(image, body + owner.Offset, new byte[] { 0x11, 9 }, new byte[] { 0, 0 });
        Replace(image, body + call.Offset + 1, BitConverter.GetBytes(target.MetadataToken.ToInt32()),
            BitConverter.GetBytes(stockPlacement.MetadataToken.ToInt32()));
    }

    private static void RestoreExplicitTooltipPlacement(byte[] image, ModuleDefinition module)
    {
        foreach (var controller in new[] { "BuildController", "BuyController", "BlueprintController" })
        {
            var type = module.GetType("Sims3.UI." + controller);
            var method = type.Methods.Single(candidate => candidate.Name == "Sims3.UI.ITooltippable.CreateTooltip");
            var instructions = method.Body.Instructions;
            var place = instructions.SingleOrDefault(instruction => CallsTooltipManager(instruction, "PlaceCatalogTooltip"));
            if (place == null) continue;

            var fit = instructions.Single(instruction => CallsTooltipManager(instruction, "FitCatalogTooltipAnimation"));
            var start = instructions.TakeWhile(instruction => instruction != place).Last(instruction =>
                instruction.OpCode == OpCodes.Stfld &&
                ((FieldReference)instruction.Operand).FullName == "System.Single Sims3.SimIFace.Vector2::y").Next;
            var end = fit.Next.Next;
            if (start.OpCode != OpCodes.Ldarg_0 || start.Next.OpCode != OpCodes.Ldfld ||
                fit.Next.OpCode != OpCodes.Stloc || end.OpCode != OpCodes.Ldarg_3 ||
                end.Next.Next.OpCode != OpCodes.Stobj || end.Offset - start.Offset != 103)
                throw new InvalidDataException("Unexpected catalog tooltip placement block in " + controller);
            ClearInstructionBlock(image, method, start, end);
        }

        foreach (var method in module.GetTypes().SelectMany(type => type.Methods)
            .Where(candidate => candidate.HasBody && candidate.Name == "CreateExternalTraitsTooltip"))
        {
            var fit = method.Body.Instructions.SingleOrDefault(instruction =>
                CallsTooltipManager(instruction, "FitExternalTraitTooltip"));
            if (fit == null) continue;
            var owner = fit.Previous.Previous;
            var constructor = owner.Previous.Operand as MethodReference;
            if (owner.OpCode != OpCodes.Ldarg || owner.Operand != method.Parameters[1] ||
                fit.Previous.OpCode != OpCodes.Ldarg || fit.Previous.Operand != method.Parameters[2] ||
                owner.Previous.OpCode != OpCodes.Newobj || constructor == null ||
                constructor.DeclaringType.FullName != "Sims3.UI.CASTraitsTooltip" || fit.Next.OpCode != OpCodes.Ret)
                throw new InvalidDataException("Unexpected external trait tooltip placement block in " + method.FullName);
            ClearInstructionBlock(image, method, owner, fit.Next);
        }
    }

    private static bool CallsTooltipManager(Instruction instruction, string name)
    {
        var target = instruction.Operand as MethodReference;
        return instruction.OpCode == OpCodes.Call && target != null &&
            target.DeclaringType.FullName == "Sims3.UI.TooltipManager" && target.Name == name;
    }

    private static void ClearInstructionBlock(byte[] image, MethodDefinition method, Instruction start, Instruction end)
    {
        foreach (var instruction in method.Body.Instructions)
        {
            var target = instruction.Operand as Instruction;
            var targets = instruction.Operand as Instruction[];
            if ((target != null && target.Offset > start.Offset && target.Offset < end.Offset) ||
                (targets != null && targets.Any(item => item.Offset > start.Offset && item.Offset < end.Offset)))
                throw new InvalidDataException("Unexpected jump into replaced block in " + method.FullName);
        }

        // Keep the surrounding method's branch offsets and metadata tokens.
        Array.Clear(image, CodeOffset(image, method.RVA) + start.Offset, end.Offset - start.Offset);
    }

    private static void PreserveCatalogThumbnailRequest(byte[] image, ModuleDefinition module)
    {
        var type = module.GetType("Sims3.UI.BuyController");
        var helper = type.Methods.SingleOrDefault(method => method.Name == "SetBuyCatalogThumbnail");
        if (helper == null) return;
        var instructions = helper.Body.Instructions;
        var request = instructions.Single(instruction => instruction.OpCode == OpCodes.Call &&
            ((MethodReference)instruction.Operand).FullName ==
                "Sims3.UI.UIImage Sims3.UI.UIManager::GetThumbnailImage(Sims3.SimIFace.ThumbnailKey)");
        var start = instructions[0];
        var stock = request.Previous.Previous;
        if (start.OpCode == OpCodes.Br_S && start.Operand == stock) return;

        var tier = instructions[2].Operand as FieldReference;
        var scale = instructions[5].Operand as MethodReference;
        if (start.OpCode != OpCodes.Ldarga_S || instructions[2].OpCode != OpCodes.Stfld || tier == null ||
            tier.DeclaringType.FullName != "Sims3.SimIFace.ThumbnailKey" || tier.Name != "mSize" ||
            instructions[5].OpCode != OpCodes.Callvirt || scale == null ||
            scale.DeclaringType.FullName != "Sims3.UI.ImageDrawable" || scale.Name != "set_Scale" ||
            stock.OpCode != OpCodes.Ldarg_0 || request.Previous.OpCode != OpCodes.Ldarg_1)
            throw new InvalidDataException("Unexpected catalog thumbnail request");

        ClearInstructionBlock(image, helper, start, stock);
        int body = CodeOffset(image, helper.RVA);
        image[body] = (byte)OpCodes.Br_S.Value;
        image[body + 1] = checked((byte)(stock.Offset - 2));
    }

    private static void UseScaledThumbnailSizeSetter(byte[] image, ModuleDefinition module, float scale)
    {
        var type = module.GetType("Sims3.UI.TableThumbAndTextController");
        var setter = type.Methods.Single(method => method.Name == "set_ImageSize");
        int body = CodeOffset(image, setter.RVA);
        foreach (var offset in new[] { 0x5a, 0x67, 0x89 })
        {
            var instruction = setter.Body.Instructions.Single(item => item.Offset == offset);
            float stock = offset == 0x89 ? 8f : 3f;
            if (instruction.OpCode != OpCodes.Ldc_R4 ||
                !new[] { stock, stock * 1.5f, stock * 2f }.Contains((float)instruction.Operand))
                throw new InvalidDataException("Unexpected thumbnail geometry in " + setter.FullName);
            Patch(image, body + instruction.Offset, instruction, stock * scale);
        }

        var duplicate = type.Methods.SingleOrDefault(method => method.Name == "SetHdCollectionImageSize");
        if (duplicate == null) return;
        var previous = BitConverter.GetBytes(duplicate.MetadataToken.ToInt32());
        var next = BitConverter.GetBytes(setter.MetadataToken.ToInt32());
        foreach (var method in module.GetTypes().SelectMany(owner => owner.Methods).Where(method => method.HasBody))
        {
            foreach (var call in method.Body.Instructions.Where(item =>
                item.OpCode == OpCodes.Callvirt && Equals(item.Operand, duplicate)))
                Replace(image, CodeOffset(image, method.RVA) + call.Offset + 1, previous, next);
        }
    }

    private static void PatchTableDivider(byte[] image, ModuleDefinition module, float width)
    {
        var type = module.GetType("Sims3.UI.TableContainer");
        var method = type.Methods.Single(candidate => candidate.Name == "UpdateGridSize");
        var instructions = method.Body.Instructions;
        var initial = instructions.Single(instruction => instruction.Offset == 0x39);
        var perColumn = instructions.Single(instruction => instruction.Offset == 0x110);
        var flag = type.Fields.Single(field => field.Name == "mbAddColumnDivider");
        var token = BitConverter.GetBytes(flag.MetadataToken.ToInt32());
        int body = CodeOffset(image, method.RVA);

        // The flag is Boolean. Multiplying it by the divider width keeps the original IL size.
        var scaled = new byte[] { 0x22 }.Concat(BitConverter.GetBytes(width))
            .Concat(new byte[] { 0x02, 0x7b }).Concat(token)
            .Concat(new byte[] { 0x6b, 0x5a, 0x0a }).ToArray();
        if (initial.OpCode == OpCodes.Ldc_R4)
        {
            if (!Equals(initial.Operand, perColumn.Operand))
                throw new InvalidDataException("Mismatched table divider widths");
            var before = (byte[])scaled.Clone();
            Array.Copy(BitConverter.GetBytes((float)initial.Operand), 0, before, 1, 4);
            Replace(image, body + initial.Offset, before, scaled);
        }
        else
        {
            var stock = new byte[] { 0x02, 0x7b }.Concat(token)
                .Concat(new byte[] { 0x2d, 0x03, 0x16, 0x2b, 0x01, 0x17, 0x6b, 0x0a }).ToArray();
            if (!Equals(perColumn.Operand, 1f))
                throw new InvalidDataException("Unexpected stock table divider width");
            Replace(image, body + initial.Offset, stock, scaled);
        }
        Patch(image, body + perColumn.Offset, perColumn, width);
    }

    private static void PatchFamilyTreePadding(byte[] image, ModuleDefinition module, float padding)
    {
        var type = module.GetType("Sims3.UI.FamilyTreeDialog");
        var method = type.Methods.Single(candidate => candidate.Name == "RefreshTree");
        var instructions = method.Body.Instructions;
        var setup = instructions.Single(instruction => instruction.Offset == 0x7b);
        var index = method.Body.Variables[5];
        var contentWidth = method.Body.Variables[10];
        if (!method.Body.InitLocals || contentWidth.VariableType.MetadataType != MetadataType.Single ||
            instructions.TakeWhile(instruction => instruction != setup)
                .Any(instruction => instruction.Operand == index || instruction.Operand == contentWidth))
            throw new InvalidDataException("Unexpected family tree padding locals");

        int body = CodeOffset(image, method.RVA);
        // The child index starts at zero. Store the shared float padding in the later content-width local.
        var scaledSetup = new byte[] { 0x22 }.Concat(BitConverter.GetBytes(padding))
            .Concat(new byte[] { 0x13, 0x0a, 0x00 }).ToArray();
        var scaledVector = new byte[] { 0x11, 0x0a, 0x25, 0x00, 0x00 };
        var beforeSetup = new byte[] { 0x1b, 0x0d, 0x1b, 0x13, 0x04, 0x16, 0x13, 0x05 };
        var beforeVector = new byte[] { 0x09, 0x6b, 0x11, 0x04, 0x6b };
        if (setup.OpCode == OpCodes.Ldc_R4)
        {
            beforeSetup = (byte[])scaledSetup.Clone();
            Array.Copy(BitConverter.GetBytes((float)setup.Operand), 0, beforeSetup, 1, 4);
            beforeVector = scaledVector;
        }
        Replace(image, body + setup.Offset, beforeSetup, scaledSetup);
        Replace(image, body + 0xdc, beforeVector, scaledVector);
        Replace(image, body + 0xf2, beforeVector, scaledVector);
    }

    public static void RetargetPickerScale(ModuleDefinition module)
    {
        var picker = module.GetType("Sims3.UI.ObjectPicker");
        var method = picker.Methods.Single(candidate => candidate.Name == "RepopulateHeaders");
        var code = method.Body.Instructions;
        var width = code[280];
        var rowHeight = code[345];
        var availableHeight = code[367];
        var pitch = code[371];
        var rowCount = code[373];
        if (width.OpCode != OpCodes.Ldc_I4_2 || width.Next.OpCode != OpCodes.Mul ||
            width.Previous.Operand != method.Body.Variables[5] ||
            width.Next.Next.OpCode != OpCodes.Stloc || width.Next.Next.Operand != method.Body.Variables[5] ||
            rowHeight.OpCode != OpCodes.Ldc_I4_2 || rowHeight.Previous.OpCode != OpCodes.Ldloc_1 ||
            rowHeight.Next.OpCode != OpCodes.Mul ||
            !Calls(rowHeight.Next.Next, "set_RowHeight") ||
            availableHeight.OpCode != OpCodes.Ldloc_S || availableHeight.Operand != method.Body.Variables[10] ||
            pitch.Previous.OpCode != OpCodes.Add || pitch.OpCode != OpCodes.Ldc_I4_2 ||
            pitch.Next.OpCode != OpCodes.Mul || rowCount.OpCode != OpCodes.Div_Un ||
            !Calls(rowCount.Next, "set_VisibleRows"))
            throw new InvalidDataException("Unexpected Object Picker dimensions");

        var il = method.Body.GetILProcessor();
        foreach (var scale in new[] { width, rowHeight })
        {
            scale.OpCode = OpCodes.Ldc_I4_3;
            // The column and row setters store whole pixels. Round half pixels up.
            InsertAfter(il, scale.Next, Instruction.Create(OpCodes.Ldc_I4_1), Instruction.Create(OpCodes.Add),
                Instruction.Create(OpCodes.Ldc_I4_2), Instruction.Create(OpCodes.Div_Un));
        }

        // Divide by the scaled pitch, including its stock divider, without rounding it first.
        InsertAfter(il, availableHeight, Instruction.Create(OpCodes.Conv_U8), Instruction.Create(OpCodes.Ldc_I8, 2L),
            Instruction.Create(OpCodes.Mul));
        pitch.OpCode = OpCodes.Conv_U8;
        InsertAfter(il, pitch, Instruction.Create(OpCodes.Ldc_I8, 3L));
        InsertAfter(il, rowCount, Instruction.Create(OpCodes.Conv_U4));
    }

    private static bool Calls(Instruction instruction, string name)
    {
        var method = instruction.Operand as MethodReference;
        return instruction.OpCode == OpCodes.Callvirt && method != null &&
            method.DeclaringType.FullName == "Sims3.UI.TableContainer" && method.Name == name;
    }

    private static void InsertAfter(ILProcessor il, Instruction anchor, params Instruction[] additions)
    {
        foreach (var instruction in additions)
        {
            il.InsertAfter(anchor, instruction);
            anchor = instruction;
        }
    }

    private static string Format(object value)
    {
        return Convert.ToString(value, CultureInfo.InvariantCulture);
    }

    private static IEnumerable<TypeDefinition> Types(IEnumerable<TypeDefinition> roots)
    {
        foreach (var type in roots)
        {
            yield return type;
            foreach (var child in Types(type.NestedTypes)) yield return child;
        }
    }

    private static int CodeOffset(byte[] image, int rva)
    {
        int start = ImageOffset(image, rva);
        if ((image[start] & 3) == 2) return start + 1;
        if ((image[start] & 3) == 3) return start + (image[start + 1] >> 4) * 4;
        throw new InvalidDataException("Invalid method code RVA " + rva);
    }

    private static int ImageOffset(byte[] image, int rva)
    {
        int pe = BitConverter.ToInt32(image, 0x3c);
        int count = BitConverter.ToUInt16(image, pe + 6);
        int first = pe + 24 + BitConverter.ToUInt16(image, pe + 20);
        for (int i = 0; i < count; i++)
        {
            int section = first + 40 * i;
            int relative = rva - BitConverter.ToInt32(image, section + 12);
            if (relative < 0 || relative >= BitConverter.ToInt32(image, section + 16)) continue;
            return BitConverter.ToInt32(image, section + 20) + relative;
        }
        throw new InvalidDataException("Invalid managed image RVA " + rva);
    }

    private static void PatchArray(byte[] image, ModuleDefinition module, FloatArrayEdit edit)
    {
        var owner = module.GetType(edit.Owner);
        var stores = owner.Methods.Where(method => method.IsConstructor && method.HasBody)
            .SelectMany(method => method.Body.Instructions)
            .Where(instruction => instruction.OpCode.Code == Code.Stfld &&
                ((FieldReference)instruction.Operand).Name == edit.TargetField);
        var call = stores.Single().Previous;
        var token = call.Previous;
        if (call.OpCode.Code != Code.Call || ((MethodReference)call.Operand).FullName !=
            "System.Void System.Runtime.CompilerServices.RuntimeHelpers::InitializeArray(System.Array,System.RuntimeFieldHandle)" ||
            token.OpCode.Code != Code.Ldtoken || !(token.Operand is FieldReference))
            throw new InvalidDataException("Unexpected array initializer for " + edit.TargetField);

        var data = ((FieldReference)token.Operand).Resolve();
        var before = edit.Before.SelectMany(value => BitConverter.GetBytes(value)).ToArray();
        var after = edit.After.SelectMany(value => BitConverter.GetBytes(value)).ToArray();
        if (before.Length != after.Length || !before.SequenceEqual(data.InitialValue))
            throw new InvalidDataException("Unexpected array values for " + edit.TargetField);
        Replace(image, ImageOffset(image, data.RVA), before, after);
    }

    private static void Patch(byte[] image, int offset, Instruction instruction, double value)
    {
        if (instruction.OpCode.Size != 1 || image[offset] != (byte)instruction.OpCode.Value)
            throw new InvalidDataException("Unexpected IL opcode at file offset " + offset);
        byte[] before, after;
        switch (instruction.OpCode.Code)
        {
            case Code.Ldc_I4_S:
                before = new[] { unchecked((byte)(sbyte)instruction.Operand) };
                after = new[] { unchecked((byte)checked((sbyte)value)) };
                break;
            case Code.Ldc_I4:
                before = BitConverter.GetBytes((int)instruction.Operand);
                after = BitConverter.GetBytes(checked((int)value));
                break;
            case Code.Ldc_R4:
                before = BitConverter.GetBytes((float)instruction.Operand);
                after = BitConverter.GetBytes((float)value);
                break;
            case Code.Ldc_R8:
                before = BitConverter.GetBytes((double)instruction.Operand);
                after = BitConverter.GetBytes(value);
                break;
            default:
                throw new InvalidDataException("Unsupported geometry operand " + instruction);
        }
        Replace(image, offset + 1, before, after);
    }

    private static void Replace(byte[] image, int offset, byte[] before, byte[] after)
    {
        if (offset + before.Length > image.Length)
            throw new InvalidDataException("Truncated geometry at file offset " + offset);
        for (int i = 0; i < before.Length; i++)
            if (before[i] != image[offset + i])
                throw new InvalidDataException("Unexpected geometry at file offset " + offset);
        Array.Copy(after, 0, image, offset, after.Length);
    }
}
