using System;
using System.Linq;
using System.IO;
using Mono.Cecil;
using Mono.Cecil.Cil;

public static class NoStorePatcher
{
    public static void PatchUI(AssemblyDefinition assembly)
    {
        RequireAssembly(assembly, "UI");
        var browser = Type(assembly, "Sims3.UI.InGameBrowser");
        ReturnFalse(Method(browser, "get_Enable"));
        Ignore(browser, "ShowBuySimPointsPage", "ShowBuySims4Page");

        var menu = Type(assembly, "Sims3.UI.GameEntry.MainMenu");
        Ignore(menu, "InGameStoreTask", "OnInGameStoreClick", "ShowDownloadMainMenuSetTask",
            "RequestUpdateSimPoints", "UpdateUserSimPoints");
        var visibility = Method(menu, "SetupSocialFeaturesButtons");
        HideWhenLoggedIn(visibility, "mUserSimPoints");
        HideWhenLoggedIn(visibility, "mBuySimPointsButton");

        var buy = Type(assembly, "Sims3.UI.BuyController");
        Ignore(buy, "InGameStoreTask", "OnShopModeButtonClick");
        var buyInit = Method(buy, "Init");
        // Run the original Store-only button suppression independently of service reachability.
        var reachability = buyInit.Body.Instructions.Single(i =>
            Calls(i, "Sims3.SimIFace.OnlineFeatures", "IsSims3ServiceUnreachable") &&
            i.Next.OpCode.Code == Code.Brfalse_S &&
            i.Next.Next.Next.Operand is FieldReference &&
            ((FieldReference)i.Next.Next.Next.Operand).Name == "mButtonShopModeSortByRoom");
        reachability.OpCode = OpCodes.Ldc_I4_1;
        reachability.Operand = null;

        foreach (var type in new[] { "Sims3.UI.BuildController", "Sims3.UI.BlueprintController",
            "Sims3.UI.CAS.CASPuck", "Sims3.UI.Hud.PuckController" })
            Ignore(Type(assembly, type), "InGameStoreTask");

        var window = Type(assembly, "Sims3.UI.WindowBase");
        var hide = CreateHideMethod(window);
        var reset = Method(menu, "ResetSocialFeaturesButtons");
        HideAssignedControls(reset, hide, "mBuySims4Window", "mBuySimPointsButton", "mUserSimPoints");
        HideAssignedControls(buyInit, hide, "mBuySimPointsButton");

        var options = Type(assembly, "Sims3.UI.OptionsDialog");
        HideAssignedControls(Method(options, "InitGamePlayOptions"), hide, "mEnableInGameStoreButton");
    }

    public static void PatchGameplay(AssemblyDefinition assembly)
    {
        RequireAssembly(assembly, "Sims3GameplaySystems");
        var model = Type(assembly, "Sims3.Gameplay.UI.StoreUIModel");
        foreach (var name in new[] { "GetCASFeaturedStoreItems", "GetMainMenuFeaturedStoreItems",
            "GetFeaturedTNSItems", "GetFeaturedTNSListItems" })
            ReturnEmptyList(Method(model, name));

        var buildBuyLists = model.Methods.Where(m => m.Name == "GetBBFeaturedStoreItems").ToArray();
        if (buildBuyLists.Length != 2)
            throw new InvalidOperationException("Expected both build/buy offer selectors.");
        foreach (var method in buildBuyLists)
            ReturnEmptyList(method);

        ReturnFalse(Method(model, "PurchaseFeaturedStoreItem"));
        Ignore(Type(assembly, "Sims3.Gameplay.UI.BuildBuyModel"), "AddStoreTNSMessages");
    }

    private static void RequireAssembly(AssemblyDefinition assembly, string name)
    {
        if (assembly.Name.Name != name)
            throw new InvalidOperationException("Expected " + name + ", got " + assembly.Name.Name);
    }

    private static TypeDefinition Type(AssemblyDefinition assembly, string name)
    {
        var type = assembly.MainModule.GetType(name);
        if (type == null)
            throw new InvalidOperationException("Missing game type " + name);
        return type;
    }

    private static MethodDefinition Method(TypeDefinition type, string name)
    {
        return type.Methods.Single(m => m.Name == name);
    }

    private static ILProcessor ResetBody(MethodDefinition method)
    {
        if (!method.HasBody)
            throw new InvalidOperationException("Expected managed code in " + method.FullName);
        method.Body = new MethodBody(method);
        return method.Body.GetILProcessor();
    }

    private static void ReturnFalse(MethodDefinition method)
    {
        if (method.ReturnType.MetadataType != MetadataType.Boolean)
            throw new InvalidOperationException("Expected Boolean return from " + method.FullName);
        var il = ResetBody(method);
        il.Emit(OpCodes.Ldc_I4_0);
        il.Emit(OpCodes.Ret);
    }

    private static void Ignore(TypeDefinition type, params string[] names)
    {
        foreach (var name in names)
        {
            var method = Method(type, name);
            if (method.ReturnType.MetadataType != MetadataType.Void)
                throw new InvalidOperationException("Expected Void return from " + method.FullName);
            ResetBody(method).Emit(OpCodes.Ret);
        }
    }

    private static void ReturnEmptyList(MethodDefinition method)
    {
        var list = method.ReturnType as GenericInstanceType;
        if (list == null || list.ElementType.FullName != "System.Collections.Generic.List`1")
            throw new InvalidOperationException("Expected a list return from " + method.FullName);
        var constructor = new MethodReference(".ctor", method.Module.TypeSystem.Void, list) { HasThis = true };
        var il = ResetBody(method);
        il.Emit(OpCodes.Newobj, constructor);
        il.Emit(OpCodes.Ret);
    }

    private static bool Calls(Instruction instruction, string type, string method)
    {
        var target = instruction.Operand as MethodReference;
        return target != null && target.DeclaringType.FullName == type && target.Name == method;
    }

    private static void HideWhenLoggedIn(MethodDefinition method, string fieldName)
    {
        var value = method.Body.Instructions.Single(i =>
            i.OpCode == OpCodes.Ldc_I4_1 && i.Previous.OpCode == OpCodes.Ldfld &&
            ((FieldReference)i.Previous.Operand).Name == fieldName &&
            Calls(i.Next, "Sims3.UI.WindowBase", "set_Visible"));
        value.OpCode = OpCodes.Ldc_I4_0;
    }

    private static MethodDefinition CreateHideMethod(TypeDefinition window)
    {
        var hide = new MethodDefinition("HideStoreControl",
            MethodAttributes.Assembly | MethodAttributes.Static, window.Module.TypeSystem.Void);
        hide.Parameters.Add(new ParameterDefinition("control", ParameterAttributes.None, window));
        window.Methods.Add(hide);
        var il = hide.Body.GetILProcessor();
        var done = il.Create(OpCodes.Ret);
        il.Emit(OpCodes.Ldarg_0);
        il.Emit(OpCodes.Brfalse_S, done);
        il.Emit(OpCodes.Ldarg_0);
        il.Emit(OpCodes.Ldc_I4_0);
        il.Emit(OpCodes.Callvirt, Method(window, "set_Visible"));
        il.Append(done);
        return hide;
    }

    private static void HideAssignedControls(MethodDefinition method, MethodDefinition hide, params string[] fields)
    {
        var il = method.Body.GetILProcessor();
        foreach (var name in fields)
        {
            var store = method.Body.Instructions.Single(i => i.OpCode == OpCodes.Stfld &&
                ((FieldReference)i.Operand).Name == name);
            var pushThis = il.Create(OpCodes.Ldarg_0);
            var pushControl = il.Create(OpCodes.Ldfld, (FieldReference)store.Operand);
            il.InsertAfter(store, pushThis);
            il.InsertAfter(pushThis, pushControl);
            il.InsertAfter(pushControl, il.Create(OpCodes.Call, hide));
        }

        // Inserting instructions can push existing short branches out of range.
        foreach (var i in method.Body.Instructions)
        {
            switch (i.OpCode.Code)
            {
                case Code.Br_S: i.OpCode = OpCodes.Br; break;
                case Code.Brfalse_S: i.OpCode = OpCodes.Brfalse; break;
                case Code.Brtrue_S: i.OpCode = OpCodes.Brtrue; break;
                case Code.Beq_S: i.OpCode = OpCodes.Beq; break;
                case Code.Bne_Un_S: i.OpCode = OpCodes.Bne_Un; break;
                case Code.Bge_S: i.OpCode = OpCodes.Bge; break;
                case Code.Bge_Un_S: i.OpCode = OpCodes.Bge_Un; break;
                case Code.Bgt_S: i.OpCode = OpCodes.Bgt; break;
                case Code.Bgt_Un_S: i.OpCode = OpCodes.Bgt_Un; break;
                case Code.Ble_S: i.OpCode = OpCodes.Ble; break;
                case Code.Ble_Un_S: i.OpCode = OpCodes.Ble_Un; break;
                case Code.Blt_S: i.OpCode = OpCodes.Blt; break;
                case Code.Blt_Un_S: i.OpCode = OpCodes.Blt_Un; break;
                case Code.Leave_S: i.OpCode = OpCodes.Leave; break;
            }
        }
    }
}


public sealed class NoStoreAssemblyResolver : DefaultAssemblyResolver
{
    public void AddReference(Stream source)
    {
        var reference = AssemblyDefinition.ReadAssembly(source, new ReaderParameters { AssemblyResolver = this });
        RegisterAssembly(reference);
    }
}
