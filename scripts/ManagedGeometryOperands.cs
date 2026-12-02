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
    public static void Retarget(string source, string target, IEnumerable<Edit> edits, IEnumerable<FloatArrayEdit> arrays)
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
        }
        File.WriteAllBytes(target, image);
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
