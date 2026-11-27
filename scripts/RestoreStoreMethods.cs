using System;
using System.Collections.Generic;
using System.Linq;
using Mono.Cecil;
using Mono.Cecil.Cil;

public static class RestoreStoreMethods
{
    private static MethodDefinition Method(ModuleDefinition module, string type, string name)
    {
        return module.GetType(type).Methods.Single(method => method.Name == name);
    }

    private static void Restore(ModuleDefinition stock, ModuleDefinition hd, string type, params string[] names)
    {
        foreach (var source in stock.GetType(type).Methods.Where(method => names.Contains(method.Name)))
        {
            var target = hd.GetType(type).Methods.SingleOrDefault(method => method.FullName == source.FullName);
            if (target == null) throw new InvalidOperationException(source.FullName);
            try { CopyBody(source, target); }
            catch (Exception error) { throw new InvalidOperationException("Restoring " + source.FullName, error); }
        }
    }

    private static TypeReference TypeIn(ModuleDefinition module, TypeReference type)
    {
        if (type is GenericParameter)
            return type;
        if (type is GenericInstanceType)
        {
            var old = (GenericInstanceType)type;
            var result = new GenericInstanceType(TypeIn(module, old.ElementType));
            foreach (var arg in old.GenericArguments) result.GenericArguments.Add(TypeIn(module, arg));
            return result;
        }
        if (type is ArrayType)
        {
            var array = (ArrayType)type;
            return new ArrayType(TypeIn(module, array.ElementType), array.Rank);
        }
        if (type is ByReferenceType)
            return new ByReferenceType(TypeIn(module, ((ByReferenceType)type).ElementType));
        if (type is PointerType)
            return new PointerType(TypeIn(module, ((PointerType)type).ElementType));
        return module.GetType(type.FullName) ?? module.ImportReference(type);
    }

    private static MethodReference MethodIn(ModuleDefinition module, MethodReference method)
    {
        if (method is GenericInstanceMethod)
        {
            var generic = (GenericInstanceMethod)method;
            var result = new GenericInstanceMethod(MethodIn(module, generic.ElementMethod));
            foreach (var arg in generic.GenericArguments) result.GenericArguments.Add(TypeIn(module, arg));
            return result;
        }
        var owner = module.GetType(method.DeclaringType.FullName);
        if (owner != null)
        {
            var found = owner.Methods.SingleOrDefault(candidate => candidate.FullName == method.FullName);
            if (found == null) throw new InvalidOperationException("Missing target reference " + method.FullName);
            return found;
        }
        var reference = new MethodReference(method.Name, TypeIn(module, method.ReturnType),
            TypeIn(module, method.DeclaringType)) {
            CallingConvention = method.CallingConvention, HasThis = method.HasThis, ExplicitThis = method.ExplicitThis
        };
        foreach (var parameter in method.GenericParameters)
            reference.GenericParameters.Add(new GenericParameter(parameter.Name, reference));
        foreach (var parameter in method.Parameters)
            reference.Parameters.Add(new ParameterDefinition(TypeIn(module, parameter.ParameterType)));
        return reference;
    }

    private static void CopyBody(MethodDefinition source, MethodDefinition target)
    {
        var module = target.Module;
        var body = new MethodBody(target) {
            InitLocals = source.Body.InitLocals,
            MaxStackSize = source.Body.MaxStackSize
        };
        var copy = new Dictionary<Instruction, Instruction>();
        foreach (var variable in source.Body.Variables)
            body.Variables.Add(new VariableDefinition(TypeIn(module, variable.VariableType)));
        foreach (var original in source.Body.Instructions)
        {
            var instruction = Instruction.Create(OpCodes.Nop);
            instruction.OpCode = original.OpCode;
            body.Instructions.Add(instruction);
            copy.Add(original, instruction);
        }

        Func<Instruction, Instruction> mapped = i => i == null ? null : copy[i];
        foreach (var original in source.Body.Instructions)
        {
            var operand = original.Operand;
            var refCount = module.AssemblyReferences.Count;
            if (operand is Instruction) operand = mapped((Instruction)operand);
            else if (operand is Instruction[]) operand = ((Instruction[])operand).Select(mapped).ToArray();
            else if (operand is TypeReference) operand = TypeIn(module, (TypeReference)operand);
            else if (operand is MethodReference) operand = MethodIn(module, (MethodReference)operand);
            else if (operand is FieldReference)
            {
                var field = (FieldReference)operand;
                var owner = module.GetType(field.DeclaringType.FullName);
                operand = owner == null ? new FieldReference(field.Name, TypeIn(module, field.FieldType),
                    TypeIn(module, field.DeclaringType)) :
                    owner.Fields.Single(candidate => candidate.FullName == field.FullName);
            }
            else if (operand is ParameterDefinition)
            {
                var parameter = (ParameterDefinition)operand;
                operand = parameter.Index < 0 ? body.ThisParameter : target.Parameters[parameter.Index];
            }
            else if (operand is VariableDefinition) operand = body.Variables[((VariableDefinition)operand).Index];
            if (module.AssemblyReferences.Skip(refCount).Any(reference => reference.Name == module.Assembly.Name.Name))
                throw new InvalidOperationException("Self reference imported for " + original);
            copy[original].Operand = operand;
        }
        foreach (var handler in source.Body.ExceptionHandlers)
            body.ExceptionHandlers.Add(new ExceptionHandler(handler.HandlerType) {
                TryStart = mapped(handler.TryStart), TryEnd = mapped(handler.TryEnd),
                HandlerStart = mapped(handler.HandlerStart), HandlerEnd = mapped(handler.HandlerEnd),
                FilterStart = mapped(handler.FilterStart),
                CatchType = handler.CatchType == null ? null : TypeIn(module, handler.CatchType)
            });
        target.Body = body;
    }

    private static void RemoveHideCalls(MethodDefinition method, int expected)
    {
        var calls = method.Body.Instructions.Where(i => i.OpCode == OpCodes.Call &&
            i.Operand is MethodReference && ((MethodReference)i.Operand).Name == "HideStoreControl").ToArray();
        if (calls.Length != expected) throw new InvalidOperationException(method.FullName);
        var il = method.Body.GetILProcessor();
        foreach (var call in calls)
        {
            var field = call.Previous;
            var self = field.Previous;
            if (field.OpCode != OpCodes.Ldfld || self.OpCode != OpCodes.Ldarg_0)
                throw new InvalidOperationException("Unexpected Store visibility patch.");
            il.Remove(self);
            il.Remove(field);
            il.Remove(call);
        }
    }

    public static void RestoreUI(ModuleDefinition stock, ModuleDefinition hd)
    {
        const string browser = "Sims3.UI.InGameBrowser";
        const string menu = "Sims3.UI.GameEntry.MainMenu";
        const string buy = "Sims3.UI.BuyController";
        Restore(stock, hd, browser, "get_Enable", "ShowBuySimPointsPage", "ShowBuySims4Page");
        Restore(stock, hd, menu, "InGameStoreTask", "OnInGameStoreClick", "ShowDownloadMainMenuSetTask",
            "RequestUpdateSimPoints", "UpdateUserSimPoints");
        foreach (var controller in new[] { buy, "Sims3.UI.BuildController", "Sims3.UI.BlueprintController",
            "Sims3.UI.CAS.CASPuck", "Sims3.UI.Hud.PuckController" })
            Restore(stock, hd, controller, "InGameStoreTask");
        Restore(stock, hd, buy, "OnShopModeButtonClick");
        RemoveHideCalls(Method(hd, menu, "ResetSocialFeaturesButtons"), 3);
        RemoveHideCalls(Method(hd, "Sims3.UI.OptionsDialog", "InitGamePlayOptions"), 1);
        var visibility = Method(hd, menu, "SetupSocialFeaturesButtons");
        var stockVisibility = Method(stock, menu, "SetupSocialFeaturesButtons");
        foreach (var field in new[] { "mUserSimPoints", "mBuySimPointsButton" })
        {
            Func<Instruction, bool> storeValue = i => i.Previous != null &&
                i.Previous.Operand is FieldReference && ((FieldReference)i.Previous.Operand).Name == field &&
                i.Next != null && i.Next.Operand is MethodReference && ((MethodReference)i.Next.Operand).Name == "set_Visible" &&
                (i.OpCode == OpCodes.Ldc_I4_0 || i.OpCode == OpCodes.Ldc_I4_1);
            var before = stockVisibility.Body.Instructions.Where(storeValue).ToArray();
            var after = visibility.Body.Instructions.Where(storeValue).ToArray();
            if (before.Length != after.Length || before.Count(i => i.OpCode == OpCodes.Ldc_I4_1) != 1)
                throw new InvalidOperationException("Unexpected visibility switches for " + field);
            for (int i = 0; i < before.Length; i++)
                after[i].OpCode = before[i].OpCode;
        }
        var init = Method(hd, buy, "Init");
        RemoveHideCalls(init, 1);
        Func<Instruction, bool> gate = i => i.Next != null && i.Next.Next != null && i.Next.Next.Next != null &&
            (i.Next.OpCode == OpCodes.Brfalse || i.Next.OpCode == OpCodes.Brfalse_S) &&
            i.Next.Next.Next.Operand is FieldReference &&
            ((FieldReference)i.Next.Next.Next.Operand).Name == "mButtonShopModeSortByRoom";
        var original = Method(stock, buy, "Init").Body.Instructions.SingleOrDefault(i => gate(i) &&
            i.Next.OpCode == OpCodes.Brfalse_S && i.Operand is MethodReference &&
            ((MethodReference)i.Operand).Name == "IsSims3ServiceUnreachable");
        if (original == null) throw new InvalidOperationException("Stock BuyController Store gate missing");
        var replaced = init.Body.Instructions.SingleOrDefault(i => gate(i) && i.OpCode == OpCodes.Ldc_I4_1);
        if (replaced == null) throw new InvalidOperationException("HD BuyController Store gate missing");
        replaced.OpCode = original.OpCode;
        replaced.Operand = MethodIn(hd, (MethodReference)original.Operand);
        var window = hd.GetType("Sims3.UI.WindowBase");
        window.Methods.Remove(window.Methods.Single(method => method.Name == "HideStoreControl"));
    }

    public static void RestoreGameplay(ModuleDefinition stock, ModuleDefinition hd)
    {
        Restore(stock, hd, "Sims3.Gameplay.UI.StoreUIModel", "GetCASFeaturedStoreItems", "GetMainMenuFeaturedStoreItems",
            "GetFeaturedTNSItems", "GetFeaturedTNSListItems", "GetBBFeaturedStoreItems", "PurchaseFeaturedStoreItem");
        Restore(stock, hd, "Sims3.Gameplay.UI.BuildBuyModel", "AddStoreTNSMessages");
    }
}
