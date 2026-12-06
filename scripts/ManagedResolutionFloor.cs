using System;
using System.Linq;
using Mono.Cecil;
using Mono.Cecil.Cil;

public static class ManagedResolutionFloor
{
    private const int MinimumWidth = 1920;
    private const int MinimumHeight = 1080;

    public static void Apply(string source, string target, string references, Action<ModuleDefinition> retargetGeometry)
    {
        using (var resolver = new DefaultAssemblyResolver())
        {
            resolver.AddSearchDirectory(references);
            using (var assembly = AssemblyDefinition.ReadAssembly(source,
                new ReaderParameters { InMemory = true, AssemblyResolver = resolver }))
            {
                PatchOptions(assembly.MainModule);
                retargetGeometry(assembly.MainModule);
                assembly.Write(target);
            }
        }
    }

    private static void PatchOptions(ModuleDefinition module)
    {
        var dialog = module.GetType("Sims3.UI.OptionsDialog");
        var setup = dialog.Methods.Single(method => method.Name == "SetupResolutionMenu");
        var catalog = setup.Body.Instructions.Single(instruction => instruction.OpCode.Code == Code.Call &&
            ((MethodReference)instruction.Operand).FullName ==
                "Sims3.SimIFace.Resolution[] Sims3.SimIFace.DeviceConfig::GetResolutionList()");
        var array = (ArrayType)((MethodReference)catalog.Operand).ReturnType;
        var mode = array.ElementType;
        var fields = setup.Body.Instructions.Select(instruction => instruction.Operand)
            .OfType<FieldReference>().Where(field => field.DeclaringType.FullName == mode.FullName).ToArray();
        var width = fields.First(field => field.Name == "mWidth");
        var height = fields.First(field => field.Name == "mHeight");
        var filter = new MethodDefinition("FilterSupportedResolutions", MethodAttributes.Private | MethodAttributes.Static, array);
        filter.Parameters.Add(new ParameterDefinition("modes", ParameterAttributes.None, array));
        dialog.Methods.Add(filter);

        var copy = new MethodReference("Copy", module.TypeSystem.Void,
            new TypeReference("System", "Array", module, module.TypeSystem.CoreLibrary));
        copy.Parameters.Add(new ParameterDefinition(copy.DeclaringType));
        copy.Parameters.Add(new ParameterDefinition(copy.DeclaringType));
        copy.Parameters.Add(new ParameterDefinition(module.TypeSystem.Int32));

        var buffer = new VariableDefinition(array);
        var count = new VariableDefinition(module.TypeSystem.Int32);
        var index = new VariableDefinition(module.TypeSystem.Int32);
        var result = new VariableDefinition(array);
        foreach (var variable in new[] {buffer, count, index, result})
            filter.Body.Variables.Add(variable);
        filter.Body.InitLocals = true;
        var il = filter.Body.GetILProcessor();
        var loop = Instruction.Create(OpCodes.Ldarg_0);
        var advance = Instruction.Create(OpCodes.Ldloc, index);
        var condition = Instruction.Create(OpCodes.Ldloc, index);
        var original = Instruction.Create(OpCodes.Ldarg_0);

        il.Emit(OpCodes.Ldarg_0);
        il.Emit(OpCodes.Ldlen);
        il.Emit(OpCodes.Conv_I4);
        il.Emit(OpCodes.Newarr, mode);
        il.Emit(OpCodes.Stloc, buffer);
        il.Emit(OpCodes.Br, condition);

        il.Append(loop);
        il.Emit(OpCodes.Ldloc, index);
        il.Emit(OpCodes.Ldelema, mode);
        il.Emit(OpCodes.Ldfld, width);
        il.Emit(OpCodes.Ldc_I4, MinimumWidth);
        il.Emit(OpCodes.Blt_Un, advance);
        il.Emit(OpCodes.Ldarg_0);
        il.Emit(OpCodes.Ldloc, index);
        il.Emit(OpCodes.Ldelema, mode);
        il.Emit(OpCodes.Ldfld, height);
        il.Emit(OpCodes.Ldc_I4, MinimumHeight);
        il.Emit(OpCodes.Blt_Un, advance);
        il.Emit(OpCodes.Ldloc, buffer);
        il.Emit(OpCodes.Ldloc, count);
        il.Emit(OpCodes.Ldarg_0);
        il.Emit(OpCodes.Ldloc, index);
        il.Emit(OpCodes.Ldelem_Any, mode);
        il.Emit(OpCodes.Stelem_Any, mode);
        il.Emit(OpCodes.Ldloc, count);
        il.Emit(OpCodes.Ldc_I4_1);
        il.Emit(OpCodes.Add);
        il.Emit(OpCodes.Stloc, count);

        il.Append(advance);
        il.Emit(OpCodes.Ldc_I4_1);
        il.Emit(OpCodes.Add);
        il.Emit(OpCodes.Stloc, index);
        il.Append(condition);
        il.Emit(OpCodes.Ldarg_0);
        il.Emit(OpCodes.Ldlen);
        il.Emit(OpCodes.Conv_I4);
        il.Emit(OpCodes.Blt, loop);
        il.Emit(OpCodes.Ldloc, count);
        il.Emit(OpCodes.Brfalse, original);
        il.Emit(OpCodes.Ldloc, count);
        il.Emit(OpCodes.Ldarg_0);
        il.Emit(OpCodes.Ldlen);
        il.Emit(OpCodes.Conv_I4);
        il.Emit(OpCodes.Beq, original);
        il.Emit(OpCodes.Ldloc, count);
        il.Emit(OpCodes.Newarr, mode);
        il.Emit(OpCodes.Stloc, result);
        il.Emit(OpCodes.Ldloc, buffer);
        il.Emit(OpCodes.Ldloc, result);
        il.Emit(OpCodes.Ldloc, count);
        il.Emit(OpCodes.Call, copy);
        il.Emit(OpCodes.Ldloc, result);
        il.Emit(OpCodes.Ret);
        // Keep the stock list if filtering would leave no selectable mode.
        il.Append(original);
        il.Emit(OpCodes.Ret);

        setup.Body.GetILProcessor().InsertAfter(catalog, Instruction.Create(OpCodes.Call, filter));
        ClampRestoredMode(setup, mode, width, height);
    }

    private static void ClampRestoredMode(MethodDefinition setup, TypeReference mode, FieldReference width, FieldReference height)
    {
        var instructions = setup.Body.Instructions;
        var refresh = instructions.Single(instruction => instruction.OpCode.Code == Code.Stfld &&
            ((FieldReference)instruction.Operand).FullName == "System.UInt32 Sims3.SimIFace.Resolution::mRefresh");
        var selection = (FieldReference)refresh.Previous.Previous.Operand;
        var list = (FieldReference)instructions.First(instruction => instruction.OpCode.Code == Code.Stfld).Operand;
        var done = refresh.Next;
        var clamp = Instruction.Create(OpCodes.Ldarg_0);
        var il = setup.Body.GetILProcessor();
        var prefix = new[] {
            Instruction.Create(OpCodes.Ldarg_0),
            Instruction.Create(OpCodes.Ldflda, selection),
            Instruction.Create(OpCodes.Ldfld, width),
            Instruction.Create(OpCodes.Ldc_I4, MinimumWidth),
            Instruction.Create(OpCodes.Blt_Un_S, clamp),
            Instruction.Create(OpCodes.Ldarg_0),
            Instruction.Create(OpCodes.Ldflda, selection),
            Instruction.Create(OpCodes.Ldfld, height),
            Instruction.Create(OpCodes.Ldc_I4, MinimumHeight),
            Instruction.Create(OpCodes.Bge_Un_S, done),
            clamp,
            Instruction.Create(OpCodes.Ldfld, list),
            Instruction.Create(OpCodes.Ldlen),
            Instruction.Create(OpCodes.Brfalse_S, done),
            Instruction.Create(OpCodes.Ldarg_0),
            Instruction.Create(OpCodes.Ldfld, list),
            Instruction.Create(OpCodes.Ldc_I4_0),
            Instruction.Create(OpCodes.Ldelema, mode),
            Instruction.Create(OpCodes.Ldfld, width),
            Instruction.Create(OpCodes.Ldc_I4, MinimumWidth),
            Instruction.Create(OpCodes.Blt_Un_S, done),
            Instruction.Create(OpCodes.Ldarg_0),
            Instruction.Create(OpCodes.Ldfld, list),
            Instruction.Create(OpCodes.Ldc_I4_0),
            Instruction.Create(OpCodes.Ldelema, mode),
            Instruction.Create(OpCodes.Ldfld, height),
            Instruction.Create(OpCodes.Ldc_I4, MinimumHeight),
            Instruction.Create(OpCodes.Blt_Un_S, done),
            Instruction.Create(OpCodes.Ldarg_0),
            Instruction.Create(OpCodes.Ldarg_0),
            Instruction.Create(OpCodes.Ldfld, list),
            Instruction.Create(OpCodes.Ldc_I4_0),
            Instruction.Create(OpCodes.Ldelem_Any, mode),
            Instruction.Create(OpCodes.Stfld, selection),
        };
        // The original conditional branches cross this block on the way to
        // the menu population. Use full-width branches before inserting it.
        int insertion = instructions.IndexOf(done);
        foreach (var instruction in instructions.Take(insertion))
        {
            var target = instruction.Operand as Instruction;
            if (target == null || instructions.IndexOf(target) < insertion) continue;
            if (instruction.OpCode.Code == Code.Brfalse_S) instruction.OpCode = OpCodes.Brfalse;
            if (instruction.OpCode.Code == Code.Ble_S) instruction.OpCode = OpCodes.Ble;
        }
        foreach (var instruction in prefix) il.InsertBefore(done, instruction);
    }
}
