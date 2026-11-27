"""Audit UI PNG coverage from stock layouts, atlas maps and managed lookup names."""

import argparse
from collections import Counter, defaultdict
from contextlib import ExitStack
import json
from pathlib import Path
import re
from struct import unpack_from
from xml.etree import ElementTree as ET

from atlas import PNG, UITX, density_key, effective_resources, find_atlases, key_text, read_map, read_page, stock_packages
from color_wheel_track import TRACK_MAP, valid_full_size_track
from dbpf import index, resource
from density_records import base_density_records, grouped_density_table
from resize import LAYOUT, NAME_MAP, read_names


# Named domains traced from the stock managed call sites. A domain lists
# candidates in the installation, including variants gated by game state.
TUTORIAL_IMAGES = "Sims3.UI.TutorialetteDialog::UpdatePage"
TUTORIAL_DATA = (0x0333406C, 0, 0xD5A3D6982DCA30A3)
BUY_CATALOG = (0x0333406C, 0, 0x70AF911E8CDBEA60)
BLUEPRINT_CATALOG = (0x0333406C, 0, 0xCAB1174AE6D4B163)
CATALOG_PNG_TABLES = {
    "Sims3.UI.BuyController::LoadCategoryXML": ("BuyCatalog", BUY_CATALOG),
    "Sims3.UI.BlueprintController::LoadCategoryXML": ("BlueprintCatalog", BLUEPRINT_CATALOG),
}
FILTER_BUTTON_PNGS = r"glb_i_cc_product_filter(?:_ac)?"
ACCESSORIES_IMAGE = "Sims3.UI.CAS.CASClothingCategory::Init"
PICKER_HEADER_IMAGE = "Sims3.UI.ColumnControl::set_ImageName"
PICKER_IMAGE_COLUMN = "Sims3.UI.ObjectPicker/PickerRowController::.ctor@0162"
PICKER_IMAGE_AND_TEXT_COLUMN = "Sims3.UI.ObjectPicker/PickerRowController::.ctor@0324"
PICKER_TAB_IMAGE = "Sims3.UI.ObjectPicker::Populate@01AF"
STORE_BUFF_DATA = (0xDD3223A7, 0x01000000, 0x8C7DC944B6793A27)
NOTIFICATION_BULLET_PNG = "Sims3.UI.StyledNotification::Show@0CAD"
PICKER_TABLE_BACKGROUND = "Sims3.UI.TableContainer::set_BGImage"
CART_NAMED_IMAGE = "Sims3.UI.ShoppingCartEntryController::set_ImageName"
FILTER_CELLS = "Sims3.UI.CatalogProductFilter/Cell::SetIconAndCaption"
INFLUENCE_BACKGROUND = "Sims3.UI.InfluentialCelebrityTooltip::GetInfluenceBackground"
CAS_CHARACTER = "Sims3.UI.CAS.CASCharacter::"
COLLECTION_ICONS = "Sims3.UI.Controller.EditCollectionDialog::GetCollectionIconKey"
SCRAPBOOK = "Sims3.UI.Hud.ScrapbookDialog::"
CAS_CLOTHING_ROW = "Sims3.UI.CAS.CASClothingRow::"
CAS_BASICS = "Sims3.UI.CAS.CASBasics::"
STEREO_TABLE = (0x0333406C, 0, 0x3C18C0DE65EC32C9)
RECIPE_TABLE = (0x0333406C, 0, 0xC804E72F531C6AAD)
LIFE_EVENT_TABLE = (0x0333406C, 0, 0x9A976C90ECC75C81)
CAREER_SELECT = "Sims3.UI.CareerSelectionDialog::FillCareerInfo"
CAREER_RESPONSIBILITIES = "Sims3.UI.Hud.ActiveCareerPanel::UpdateResponsibilities"
CAREER_HUD = "Sims3.UI.Hud.CareerPanel::FillCareerInfo"
ACTIVE_CAREER_HUD = "Sims3.UI.Hud.ActiveCareerPanel::FillInInfo"
CAREER_HISTORY = "Sims3.UI.Hud.CareerPanel::FillCareerHistory"
DEGREE_HISTORY = "Sims3.UI.Hud.CareerPanel::FillDegreeHistory"
TRIP_THUMBNAIL = "Sims3.UI.TripPlannerDialog::PopulateDestinationGrids"
TRIP_CONFIRM = "Sims3.UI.TripPlannerDialog::UpdateDestination"
KNOWN_INFO_WORLD = "Sims3.UI.Hud.KnownInfoTooltip::Update"
RELATIONSHIP_HOME_WORLD = "Sims3.UI.Hud.RelationshipsPanel::AddRelationToGrid"
ALMANAC_FUTURES = "Sims3.UI.Dialogs.TimeAlmanacDialog::PopulateCauseEffectWindow"
ALMANAC_STATUE = "Sims3.UI.Dialogs.TimeAlmanacDialog::PopulateTimeStatueWindow"
APTITUDE_SCHOLARSHIP = "Sims3.UI.Dialogs.AptitudeTestModal::PopulateScoreTable"
APTITUDE_CREDITS = "Sims3.UI.Dialogs.AptitudeTestModal/SUATRowController::.ctor"
PROTEST_ROW = "Sims3.UI.Dialogs.AnnounceProtestDialog/ProtestCauseRowController::.ctor"
SIMOLOGY_PANEL = "Sims3.UI.Hud.SimologyPanel::"
PASSPORT_BOOK = "Sims3.UI.PassportBookController::"
NOTIFICATION_CELEBRITY = "Sims3.UI.StyledNotification::Show@049D"
REPORT_CARD = "Sims3.UI.Dialogs.ReportCard/ReportCardData::.ctor"
STEADY_GIG = "Sims3.UI.HUD.PerformanceCareerGigScheduleRowController::.ctor"
LUNAR_HUD = "Sims3.UI.Hud.SimDisplay::OnLunarCycleUpdate"
WINDOW_SETTER = "Sims3.UI.Window::SetImage"
RESORT_STAR_WINDOW = "Sims3.UI.Resort.ResortReviewDialog::UpdateStars"
CAREER_HOLIDAY_WINDOW = "Sims3.UI.Hud.CareerPanel::UpdateHolidays"
SOCIAL_GIFT_WINDOWS = {
    "Sims3.UI.InGameWallController::AddWallPosts": "07a7",
    "Sims3.UI.InGameWallController::UpdateGiftPosts": "036d",
    "Sims3.UI.PlayerProfileController::AddWallPosts": "07bc",
}
NOTIFICATION_IMAGE_WINDOWS = {
    "Actor": "Sims3.UI.StyledNotification::Show@0E57",
    "Target": "Sims3.UI.StyledNotification::Show@0EBB",
    "Trait": "Sims3.Gameplay.ActorSystems.Trait::GetPNGKey",
}
WINDOW_AUDIT_DIRECT_ROUTES = (NOTIFICATION_CELEBRITY, REPORT_CARD, STEADY_GIG)
EDIT_TOWN_LOT = "Sims3.UI.GameEntry.EditTownNeighborhoodPloppablesPanel/LotData::.ctor"
EDIT_TOWN_WORLD = "Sims3.UI.GameEntry.EditTownPuck::AddGridItem"
ADVENTURE_JOURNAL = "Sims3.UI.Hud.AdventureJournalDialog::.ctor"
LOADING_WORLD = "Sims3.UI.LoadingScreenController::Init"
PROFILE_ZODIAC = "Sims3.UI.OnlineDating.CreateProfileDialog::PopulateProfileWindow"
MOTIVE_TOOLTIP = "Sims3.UI.Hud.SimInfo/SimOccultInfo::.ctor"
CREDITS = "Sims3.UI.GameEntry.GameEntryCredits::LoadCredits"
SHOP_TABS = "Sims3.UI.ShoppingController::AddInventoryTab"
FILTER_BUTTON_METHODS = {
    "Sims3.UI.CatalogProductFilter::TriggerFiltersChanged",
    *(f"Sims3.UI.{controller}::CatalogProductFilterChanged"
      for controller in ("BuildController", "BuyController", "BlueprintController")),
}
# These callers use standalone logical dimensions for placement or border sizes.
INTRINSIC_PNG_DOMAINS = {
    ACCESSORIES_IMAGE, FILTER_CELLS, INFLUENCE_BACKGROUND, *FILTER_BUTTON_METHODS, *CATALOG_PNG_TABLES,
}
DYNAMIC_PNG_DOMAINS = {
    FILTER_CELLS: r"glb_i_cc(?:_(?:all|store|search|basegame|ep\d+|sp\d+))?",
    ACCESSORIES_IMAGE: r"cas_clothing_i_acc_r2",
    "Sims3.UI.GameEntry.MainMenu::OnLocaleChanged": r"logo_small_[a-z]{2}_[a-z]{2}",
    "Sims3.UI.LoadingScreenController::GetLocalizedLogoKey": r"logo_small_.+",
    "Sims3.UI.SmartphoneDialogBase::SetPhoneBackground": r"(?:futurephone|smartphone)_panel\d+",
    INFLUENCE_BACKGROUND: r"(?:tooltip_regular2|hud_celebrity_tooltip)_socialgroup[123]",
    "Sims3.UI.InfluentialCelebrityTooltip::GetInfluenceIcon": r"tooltip_icon_socialgroup0[123]_s",
    **dict.fromkeys(FILTER_BUTTON_METHODS, FILTER_BUTTON_PNGS),
}


def package_resources(stack, paths, kinds):
    resources = {}
    for path in paths:
        stream = stack.enter_context(path.open("rb"))
        for key, record in index(stream):
            if key[0] not in kinds:
                continue
            if record[2] == 0xffffffff:
                resources.pop(key, None)
            else:
                resources[key] = stream, record
    return resources


def atlas_coverage(catalog, installed):
    result = {}
    sizes = {}
    for key, stock in find_atlases(catalog).items():
        if key not in installed:
            result[key] = dict.fromkeys((tile.source for tile in stock.tiles), "stock atlas")
            continue
        candidate = read_map(resource(*installed[key]))
        expected = {}
        for tile in stock.tiles:
            page = density_key(tile.page)
            edges = tuple(edge * 2 for edge in tile.edges)
            expected[tile.source, page, edges] = tile.page
        sources = {}
        for tile in candidate.tiles:
            page = tile.page
            if key == TRACK_MAP and valid_full_size_track(installed, stock, tile):
                sources.setdefault(tile.source, "HD atlas")
                continue
            original_page = expected.get((tile.source, page, tile.edges))
            dense = original_page is not None and page in installed
            if dense and page not in sizes:
                physical = unpack_from(">II", read_page(installed, page), 16)
                original = unpack_from(">II", read_page(catalog, original_page), 16)
                sizes[page] = physical == tuple(n * 2 for n in original)
            if not dense or not sizes[page]:
                sources[tile.source] = "unexpected atlas mapping"
            else:
                sources.setdefault(tile.source, "HD atlas")
        result[key] = sources
    return result


def resource_name_hash(name):
    instance = 0xCBF29CE484222325
    for byte in name.lower().encode("utf-8"):
        instance = ((instance * 0x100000001B3) ^ byte) & 0xFFFFFFFFFFFFFFFF
    return instance


def base_png_key(name):
    return PNG, 0, resource_name_hash(name)


def search_missing_pngs(game, layout_gaps, managed_gaps, dynamic):
    keys = {row["key"] for row in layout_gaps if row["state"] == "missing source"}
    keys.update(key_text(base_png_key(row["name"])) for row in managed_gaps if row["state"] == "unresolved name")
    keys.update(row["key"] for domain in (dynamic or {}).get("domains", {}).values()
                for row in domain["gaps"] if row["state"] == "missing source")
    by_instance = defaultdict(set)
    for key in keys:
        by_instance[int(key.rsplit(":", 1)[1], 16)].add(key)
    matches = defaultdict(list)
    paths = sorted(path for path in game.rglob("*") if path.suffix.lower() in {".package", ".world"})
    atlas_maps = 0
    for path in paths:
        archive = path.relative_to(game).as_posix()
        with path.open("rb") as stream:
            for key, record in list(index(stream)):
                if key[0] == PNG and key[2] in by_instance:
                    matches[key[2]].append(dict(archive=archive, key=key_text(key), deleted=record[2] == 0xffffffff))
                elif key[0] == UITX and record[2] != 0xffffffff:
                    atlas_maps += 1
                    for tile in read_map(resource(stream, record)).tiles:
                        if tile.source[2] in by_instance:
                            matches[tile.source[2]].append(dict(archive=archive, key=key_text(tile.source),
                                                                map=key_text(key)))
    return dict(archives=len(paths), atlas_maps=atlas_maps,
                matches={key: matches.get(instance, []) for instance in sorted(by_instance)
                         for key in sorted(by_instance[instance])})


def tutorial_pages(game):
    path = game / "Game/Bin/Gameplay/GameplayData.package"
    with path.open("rb") as stream:
        root = ET.fromstring(resource(stream, dict(index(stream))[TUTORIAL_DATA]))
    rows = root.findall("Tutorialettes")
    default_product = rows[0].findtext("EPValid", "BaseGame").strip()
    pages = defaultdict(set)
    for row in rows:
        name = row.findtext("PageImage", "").strip().casefold()
        if name:
            product = (row.findtext("EPValid") or default_product).strip()
            pages[product].add(name)
    return pages


def tutorial_png_sources(selectors):
    rows = {(page["name"].casefold(), tuple(int(part, 16) for part in page["key"].split(":")), False, page["product"])
            for mode in selectors.values() for page in mode["pages"] if page["name"]}
    return "Stock Tutorialette.ParseLessons and product-aware PNG lookup", sorted(rows)


def tutorial_image_coverage(selectors, standalone_state):
    result = {}
    for mode, data in selectors.items():
        products = defaultdict(dict)
        blank = 0
        for page in data["pages"]:
            if not page["name"]:
                blank += 1
                continue
            key = page["key"]
            products[page["product"]][key] = standalone_state(tuple(int(part, 16) for part in key.split(":")))
        result[mode] = dict(lessons=data["lessons"], pages=len(data["pages"]), blank_pages=blank,
                            resources={product: Counter(states.values()) for product, states in sorted(products.items())})
    return result


def catalog_image_names(game, key):
    with (game / "Game/Bin/UI/UI.package").open("rb") as stream:
        catalog = ET.fromstring(resource(stream, dict(index(stream))[key]))
    return {node.get("image", "").strip().casefold() for node in catalog.iter()} - {""}


def favorite_png_options(game, selectors):
    """Pair the large and small favorite variants for each option and product group."""
    options = json.loads(selectors.read_text(encoding="utf-8-sig"))
    with (game / "Game/Bin/Gameplay/GameplayData.package").open("rb") as stream:
        records = dict(index(stream))
        root = ET.fromstring(resource(stream, records[STEREO_TABLE]))
        recipes = ET.fromstring(resource(stream, records[RECIPE_TABLE]))
    recipe_products = {row.findtext("Recipe_Key"): row.findtext("CodeVersion", "").strip()
                       for row in recipes.findall("Data")}
    stations = defaultdict(set)
    default = root.find("Stations").findtext("ProductVersions").strip()
    for row in root.findall("Stations"):
        if row.findtext("Station_Name", "").strip():
            stations[row.findtext("Music_Type").strip()].add(row.findtext("ProductVersions", default).strip())
    for color in options["colors"]:
        yield ("Color", color, f"cas_favorites_color_i_{color}_r2",
               f"cas_favorites_color_i_{color}_s_r2", 0, "BaseGame")
    for row in options["food"]:
        if row["option"] == "None":
            continue  # The main selector's default duplicates the Hamburger key.
        product = recipe_products.get(row["option"], "")
        yield ("Food", row["option"], row["name"], f"cas_favorites_food_i_{row['option']}_s_r2", 0, product)
    for row in options["music"]:
        name = row["name"]
        small = name[:-3] + "_s_r2" if name.endswith("_r2") else name + "_s"
        for product in stations.get(row["option"], {default}):
            group = options["product_groups"][product]
            yield ("Music", row["option"], name, small if row["option"] != "None" else None, group, product)


def favorite_png_sources(game, selectors):
    """Join names from the game assembly with groups declared by the stereo table."""
    domains = defaultdict(set)
    for kind, _, large, small, group, product in favorite_png_options(game, selectors):
        large_method = "GetMusicIcon" if kind == "Music" else f"GetFavorite{kind}Icon"
        small_method = "GetMusicIcon" if kind == "Music" else f"GetFavorite{kind}SmallIcon"
        domains[CAS_CHARACTER + large_method].add((large, group, True, product))
        if small:
            domains[CAS_CHARACTER + small_method].add((small, group, False, product))
    return {method: [(name, (PNG, group, base_png_key(name)[2]), intrinsic, product)
                     for name, group, intrinsic, product in sorted(rows)] for method, rows in domains.items()}


def memory_snapshot_coverage(game, standalone_state):
    path = game / "Game/Bin/Gameplay/GameplayData.package"
    with path.open("rb") as stream:
        tree = ET.fromstring(resource(stream, dict(index(stream))[LIFE_EVENT_TABLE]))
    references = Counter(text for node in tree.iter("LifeEventDefaultSnapshot")
                         if (text := (node.text or "").strip().casefold()))
    rows = []
    for name, count in sorted(references.items()):
        key = base_png_key(name)
        rows.append(dict(name=name, key=key_text(key), references=count, state=standalone_state(key)))
    return dict(source="DreamsAndPromisesNodes.LifeEventDefaultSnapshot",
                resources=Counter(row["state"] for row in rows), candidates=rows)


def scrapbook_png_sources(selectors):
    statistics = json.loads(selectors.read_text(encoding="utf-8-sig"))
    stat_names = {row["name"] for field in ("trophies", "reputations") for row in statistics[field] if row["name"]}
    badge_names = {row["name"] for row in statistics["badges"]}
    return {
        SCRAPBOOK + "PopulateStatsGrid": (
            "Stock memory count and reputation selectors",
            [(name, base_png_key(name), False, "BaseGame") for name in sorted(stat_names)],
        ),
        SCRAPBOOK + "UpdateSharedMemoriesBadge": (
            "Stock sharing threshold selector",
            [(name, base_png_key(name), False, "BaseGame") for name in sorted(badge_names)],
        ),
    }


def cas_style_png_sources(selectors):
    data = json.loads(selectors.read_text(encoding="utf-8-sig"))
    normal, highlight, active = (data["clothing_frames"][state] for state in ("Normal", "Highlight", "Active"))
    routes = (
        (CAS_CLOTHING_ROW + "SetWindowData", "Stock active frame", [active], True),
        (CAS_CLOTHING_ROW + "TriggerEffect", "Stock hover and restore frames", [normal, highlight, active], True),
        (CAS_CLOTHING_ROW + "UpdateSelectedStates", "Stock selected and unselected frames", [normal, active], True),
        (CAS_BASICS + "PopulateGhostGrid", "Stock ghost death icon table", data["ghost_deaths"], False),
        (CAS_BASICS + "PopulateFairyWingItemGrid", "Stock child and adult wing icon tables",
         data["child_wings"] + data["adult_wings"], False),
        (CAS_BASICS + "DynamicUpdateCurrentSimThumbnail", "Stock occult type names", data["occult_select"], True),
    )
    return {method: (source, [(name, base_png_key(name), intrinsic, "") for name in names])
            for method, source, names, intrinsic in routes}


def travel_png_sources(selectors):
    data = json.loads(selectors.read_text(encoding="utf-8-sig"))
    routes = (
        (TRIP_THUMBNAIL, "Stock TravelUtil destination icon array", "destinations", "thumbnail"),
        (TRIP_CONFIRM, "Stock TravelUtil confirmation image array", "destinations", "confirmation"),
        (KNOWN_INFO_WORLD, "Stock HudModel location icon selector for vacation worlds", "destinations", "known_info"),
        (RELATIONSHIP_HOME_WORLD, "Stock HudModel location icon selector", "locations", "name"),
        (EDIT_TOWN_WORLD, "Stock HudModel location icon selector", "locations", "name"),
        (SIMOLOGY_PANEL + "UpdateSim", "Stock HudModel location icon selector for vacation worlds", "destinations", "known_info"),
        (SIMOLOGY_PANEL + "OnSimAgeChanged", "Stock HudModel location icon selector for vacation worlds", "destinations", "known_info"),
    )
    sources = {method: (source, [(row[field], base_png_key(row[field]), False, "") for row in data[section]])
               for method, source, section, field in routes}
    journal = [row["journal_icon"] for row in data["destinations"] if row.get("journal_icon")]
    if journal:
        sources[ADVENTURE_JOURNAL] = ("Stock HudModel small destination icon selector",
                                      [(name, base_png_key(name), True, "BaseGame") for name in journal])
    return sources


def expansion_dialog_png_sources(selectors):
    data = json.loads(selectors.read_text(encoding="utf-8-sig"))
    sources = (
        (ALMANAC_FUTURES, "Stock TimeAlmanac future image fields", "future_images", "BaseGame"),
        (ALMANAC_STATUE, "Stock TimeAlmanac placeholder PNG thumbnail path", "statue_placeholder", "BaseGame"),
        (APTITUDE_SCHOLARSHIP, "Stock AptitudeTest scholarship images", "scholarship", "EP9"),
        (APTITUDE_CREDITS, "Stock AptitudeTest credits PNG thumbnail path", "credits", "EP9"),
    )
    return {method: (source, [
        (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, product)
        for row in data[section]
    ]) for method, source, section, product in sources}


def protest_png_sources(selectors):
    data = json.loads(selectors.read_text(encoding="utf-8-sig"))
    return {PROTEST_ROW: ("Stock protest row constructor and cause table", [
        (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, product)
        for section, product in (("topics", "EP9"), ("stars", "BaseGame"))
        for row in data[section]
    ])}


def simology_png_sources(selectors):
    rows = json.loads(selectors.read_text(encoding="utf-8-sig"))["images"]
    return {SIMOLOGY_PANEL + ".ctor": ("Stock Simology age and zodiac initialization", [
        (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, "")
        for row in rows
    ])}


def edit_town_png_sources(selectors):
    rows = json.loads(selectors.read_text(encoding="utf-8-sig"))
    return {EDIT_TOWN_LOT: ("Stock Edit Town lot initializer and PNG requests", [
        (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, "BaseGame")
        for row in rows
    ])}


def loading_world_png_sources(selectors):
    data = json.loads(selectors.read_text(encoding="utf-8-sig"))
    return {LOADING_WORLD: ("Stock loading screen world and save selectors", [
        (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, row["product"])
        for row in data["images"]
    ])}


def profile_and_motive_png_sources(selectors):
    data = json.loads(selectors.read_text(encoding="utf-8-sig"))
    return {
        method: (source, sorted({
            (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, row["product"])
            for row in data[section]
        }))
        for method, source, section in (
            (PROFILE_ZODIAC, "Stock dating profile zodiac keys", "dating"),
            (MOTIVE_TOOLTIP, "Stock motive tooltip image pairs", "motives"),
        )
    }


def xml_ui_png_sources(selectors):
    data = json.loads(selectors.read_text(encoding="utf-8-sig"))
    return {
        method: (source, sorted({
            (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), True, "BaseGame")
            for row in rows
        }))
        for method, source, rows in (
            (CREDITS, "Stock credits XML image entries", (row for table in data["tables"] for row in table["images"])),
            (SHOP_TABS, "Stock ShopTabs category XML image keys", data["shop_tabs"]),
        )
    }


def passport_png_sources(data):
    return {PASSPORT_BOOK + method: ("Stock passport challenge outcomes and page backgrounds", [
        (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, "")
        for section in ("backgrounds", "rewards")
        for row in images[section]
    ]) for method, images in data["pages"].items()}


def passport_stamp_coverage(data, standalone_state):
    routes = {}
    for outbound, method in ((False, "SetupInboundChallengePage"), (True, "SetupOutboundChallengePage")):
        selected = {(row["key"], row["name"]) for row in data["stamps"] if row["outbound"] == outbound}
        candidates = [
            dict(key=key, name=name, state=standalone_state(tuple(int(part, 16) for part in key.split(":"))))
            for key, name in sorted(selected)
        ]
        routes[PASSPORT_BOOK + method] = dict(
            resources=Counter(row["state"] for row in candidates),
            candidates=candidates,
        )
    return routes


def picker_image_coverage(rows, standalone_state, density_entry=None):
    candidates = []
    for row in rows:
        key = tuple(int(part, 16) for part in row["key"].split(":")) if row["key"] else None
        state = standalone_state(key) if key is not None else "no image requested"
        candidate = dict(row, state=state)
        if density_entry is not None and state == "HD standalone":
            candidate["logical_density_entry"] = density_entry(key)
        candidates.append(candidate)
    return dict(
        candidates=candidates,
        resources=Counter({row["key"]: row["state"] for row in candidates if row["key"]}.values()),
    )


def picker_header_source(selectors):
    headers = selectors.get("graphical_headers")
    if (not headers or not headers["images"] or headers["unresolved_producers"] or headers["field_writes"]
            or headers["setter_callers"] != ["System.Void Sims3.UI.ObjectPicker::RepopulateHeaders()"]):
        return {}
    return {PICKER_HEADER_IMAGE: ("Stock graphical picker header constructors", [
        (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, "BaseGame")
        for row in headers["images"]
    ])}


def picker_column_producers(selectors, column):
    owner = f"Sims3.UI.ObjectPicker/{column}"
    constructor = f"{owner}::.ctor"
    callers, writes = [], []
    for row in selectors.get("producers", []):
        method = row["method"].partition("(")[0].split(" ", 1)[1]
        if f" {constructor}(" in row["target"]:
            callers.append(method)
        if row["target"].endswith(f" {owner}::ImageName") and method != constructor:
            writes.append(method)
    return sorted(callers), sorted(writes)


def picker_column_rows(inputs):
    return sorted({
        (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, "BaseGame")
        for row in inputs
    })


def picker_image_columns(game, selectors):
    result = {}
    phone = "Sims3.UI.PhoneSimPicker::MassageData"
    photography = "Sims3.Gameplay.Skills.Photography::get_SecondaryTabs"
    callers, writes = picker_column_producers(selectors, "ImageColumn")
    if callers == sorted((phone, photography)) and writes == [phone]:
        inputs = selectors["phone"]["rows"] + selectors["photography"]["status"]
        result[PICKER_IMAGE_COLUMN] = ("Stock phone and photography image columns", picker_column_rows(inputs))

    telescope = "Sims3.Gameplay.Skills.LogicSkill::get_SecondaryTabs"
    add_buff = "Sims3.Gameplay.Actors.Sim/AddBuff/Definition::PopulatePieMenuPicker"
    callers, writes = picker_column_producers(selectors, "ImageAndTextColumn")
    buffs = selectors.get("buff_picker")
    if buffs and buffs["registered"] == buffs["authored_rows"] and callers == sorted((telescope, add_buff)) and not writes:
        for package in game.rglob("*.package"):
            with package.open("rb") as stream:
                if any(key == STORE_BUFF_DATA and record[2] != 0xffffffff for key, record in index(stream)):
                    return result  # The collector replays the stock GameplayData table.
        rows = picker_column_rows(selectors["telescope"] + buffs["images"])
        result[PICKER_IMAGE_AND_TEXT_COLUMN] = ("Stock telescope and AddBuff image columns", rows)
    return result


def picker_tab_source(selectors):
    tabs = selectors.get("tab_images")
    if not tabs or not tabs["callers"] or tabs["unresolved"]:
        return {}
    for row in selectors["producers"]:
        if (row["target"].endswith((" Sims3.UI.ObjectPicker/TabInfo::ImageName",
                                    " Sims3.UI.ObjectPicker/TabInfo::ImageProductVersion"))
                and (row["operation"] != "stfld" or " Sims3.UI.ObjectPicker/TabInfo::.ctor(" not in row["method"])):
            return {}
    images = {}
    for row in tabs["images"]:
        key = tuple(int(part, 16) for part in row["key"].split(":"))
        images.setdefault(key, (row["name"], key, True, row["product"]))
    return {PICKER_TAB_IMAGE: ("Stock ObjectPicker tab producers", sorted(images.values()))}


def window_png_sources(data):
    sources = {
        route: (source, [
            (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), route == LUNAR_HUD, product)
            for row in data[section]
        ])
        for route, source, section, product in (
            (NOTIFICATION_CELEBRITY, "Stock celebrity notification style", "celebrity", "EP3"),
            (REPORT_CARD, "Stock report card data constructor", "graduation", "EP9"),
            (STEADY_GIG, "Stock steady gig confirmation image", "steady_gig", "BaseGame"),
            (RESORT_STAR_WINDOW, "Stock resort rating and template slots", "resort_stars", "BaseGame"),
            (CAREER_HOLIDAY_WINDOW, "Stock season labels in the career calendar", "holidays", "EP8"),
            (LUNAR_HUD, "Stock phase change handler and window setter", "moon_phases", "BaseGame"),
        )
        if section in data
    } | {
        row["caller"]: ("Stock social wall gift image", [
            (row["name"], tuple(int(part, 16) for part in row["key"].split(":")), False, "BaseGame")
        ])
        for row in data.get("wall_images", [])
    }
    notification = defaultdict(set)
    for row in data.get("notification_images") or []:
        key = tuple(int(part, 16) for part in row["key"].split(":"))
        notification[NOTIFICATION_IMAGE_WINDOWS[row["slot"]]].add((row["name"], key, False, row["product"]))
    for route, rows in notification.items():
        source = "Stock trait thumbnail selector" if route == NOTIFICATION_IMAGE_WINDOWS["Trait"] else (
            "Stock notification inputs and image override branches"
        )
        sources[route] = (source, sorted(rows))
    consumer_routes = {
        "relationship": "Sims3.UI.Hud.KnownInfoTooltip::Update@04BF",
        "reward_shop": "Sims3.UI.TableThumbAndTextController::set_Icon@003A",
    }
    product_by_key = {key: product for _, key, _, product in notification[NOTIFICATION_IMAGE_WINDOWS["Trait"]]}
    trait_consumers = data.get("trait_image_consumers") or []
    for consumer, route in consumer_routes.items():
        rows = []
        for sample in trait_consumers:
            if requested := sample["requests"][consumer]:
                key = tuple(int(part, 16) for part in requested.split(":"))
                rows.append((sample["name"], key, False, product_by_key[key]))
        if rows:
            sources[route] = ("Stock trait samples replayed through the original consumer", rows)
    return sources


def window_setter_source(selectors, data, sources):
    if not data or not data.get("clear_sites") or data["clear_loads"] != 0:
        return {}
    short = f"System.Void {WINDOW_SETTER}(System.String)"
    long = f"System.Void {WINDOW_SETTER}(System.String,Sims3.SimIFace.ProductVersion)"
    actor, target = (NOTIFICATION_IMAGE_WINDOWS[slot] for slot in ("Actor", "Target"))
    covered = {
        (CAREER_HOLIDAY_WINDOW, "0132", "callvirt", long): CAREER_HOLIDAY_WINDOW,
        ("Sims3.UI.StyledNotification::Show", "0e57", "callvirt", long): actor,
        ("Sims3.UI.StyledNotification::Show", "0ebb", "callvirt", long): target,
        (RESORT_STAR_WINDOW, "0022", "callvirt", short): RESORT_STAR_WINDOW,
        (RESORT_STAR_WINDOW, "002e", "callvirt", short): RESORT_STAR_WINDOW,
        (LUNAR_HUD, "0024", "callvirt", short): LUNAR_HUD,
        **{(route, offset, "callvirt", short): route for route, offset in SOCIAL_GIFT_WINDOWS.items()},
    }
    expected = Counter(covered.keys()) + Counter({
        (WINDOW_SETTER, "0003", "call", long): 1,
        **{("Sims3.UI.StyledNotification::Hide", offset, "callvirt", short): 1 for offset in data["clear_sites"]},
    })
    observed = Counter(
        (row["method"].partition("(")[0].split(" ", 1)[1], row["offset"], row["operation"], row["target"])
        for row in selectors.get("producers", []) if row["target"] in (short, long)
    )
    routes = set(covered.values())
    if observed != expected or not routes <= sources.keys():
        return {}
    rows = set()
    for route in routes:
        rows.update(row for row in sources[route][1] if row[0] != "resort_i_empty_star")
    return {f"{WINDOW_SETTER}@0010": ("Stock callers of the shared window image setter", sorted(rows))}


def window_png_coverage(sources, standalone_state, density_entry=None):
    report = {}
    for method, (source, rows) in sources.items():
        if method in WINDOW_AUDIT_DIRECT_ROUTES:
            continue
        candidates = [dict(name=name, key=key_text(key), state=standalone_state(key), product=product)
                      for name, key, _, product in rows]
        report[method] = dict(source=source, resources=Counter(row["state"] for row in candidates), candidates=candidates)
        if density_entry is not None and any(needs_density for _, _, needs_density, _ in rows):
            report[method]["density_table_gaps"] = [
                dict(name=name, key=key_text(key)) for name, key, needs_density, _ in rows if needs_density
                and standalone_state(key) == "HD standalone" and not density_entry(key)
            ]
    return report


def career_png_sources(game):
    path = game / "Game/Bin/Gameplay/GameplayData.package"
    with path.open("rb") as stream:
        records = dict(index(stream))
        tables = {}
        for name in ("Careers", "ActiveCareers", "SkillBasedCareers", "AcademicDegrees", "BoardingSchool"):
            key = (0x0333406C, 0, base_png_key(name)[2])
            tables[name] = ET.fromstring(resource(stream, records[key]))

    degree_icons = (("AcademicDegrees", "Degrees", "AcademicDegreeIcon"),)
    occupation_icons = (
        ("Careers", "CareerList", "WorkInteractionIcon"),
        ("ActiveCareers", "ActiveCareers", "Work_Icon"),
        ("SkillBasedCareers", "SkillBasedCareers", "HUD_Icon"),
    ) + degree_icons
    occupation_source = "Stock occupation HUD icon fields and AcademicDegrees"
    fields_by_method = {
        CAREER_SELECT: ("Careers and XP-based career color icons", (
            ("Careers", "CareerList", "DreamsAndPromisesIcon"),
            ("ActiveCareers", "ActiveCareers", "Wishes_Icon"),
            ("SkillBasedCareers", "SkillBasedCareers", "Wishes_Icon"),
        )),
        CAREER_RESPONSIBILITIES: ("XP-based career responsibility icons", tuple(
            (table, table, f"Career_Responsibility_Icon_{number}")
            for table in ("ActiveCareers", "SkillBasedCareers") for number in range(1, 5)
        )),
        CAREER_HUD: (occupation_source, occupation_icons),
        ACTIVE_CAREER_HUD: (occupation_source, occupation_icons),
        CAREER_HISTORY: (occupation_source + " and BoardingSchool", occupation_icons + (
            ("BoardingSchool", "BoardingSchool", "CareerPanelIconName"),
        )),
        DEGREE_HISTORY: ("AcademicDegrees.Degrees.AcademicDegreeIcon", degree_icons),
    }
    result = {}
    for method, (source, fields) in fields_by_method.items():
        names = {text for table, row, field in fields for node in tables[table].findall(row)
                 if (text := node.findtext(field, "").strip().casefold())}
        if method == CAREER_HISTORY:
            names.add("w_simple_school_career_s")
        result[method] = (source, [(name, base_png_key(name), False, "") for name in sorted(names)])
    return result


def standalone_density_table(executable):
    return base_density_records(executable.read_bytes())


def density_record_check(executable, standalone):
    image = executable.read_bytes()
    entries = {(0, instance): size for instance, size in base_density_records(image).items()}
    entries.update(grouped_density_table(image)[1])

    def matches(key):
        size = entries.get(key[1:])
        return size is not None and size == unpack_from(">II", read_page(standalone, key), 16)

    return matches


def unreferenced_picker_setters(selectors, layout_hints):
    setters = selectors.get("named_setters")
    if setters is None:
        return {}
    result = {}
    if (PICKER_TABLE_BACKGROUND not in layout_hints and
            [(row["method"], row["target"]) for row in setters["table_background"]] == [
                ("System.Void Sims3.UI.ObjectPicker::set_BGImage(System.String)",
                 "System.Void Sims3.UI.TableContainer::set_BGImage(System.String)")
            ]):
        result[PICKER_TABLE_BACKGROUND] = "Only forwarded by an otherwise unreferenced stock setter"
    if CART_NAMED_IMAGE not in layout_hints and not setters["cart_image"]:
        result[CART_NAMED_IMAGE] = "No named-image producer in the audited stock assemblies or layout properties"
    return result


def stock_notification_bullet_input(selectors):
    bullet = selectors.get("notification_bullets")
    if not bullet:
        return {}
    kinds = {row["notification_input"] for row in bullet["inputs"]}
    if kinds != {"null list argument", "null list assignment",
                 "forwarded overload argument", "forwarded gameplay format field"}:
        return {}
    return {NOTIFICATION_BULLET_PNG: "Stock callers supply a null bullet list and format wrappers only forward it"}


def dynamic_png_coverage(game, routes, by_name, standalone_state, density_entry=None, resolved=None,
                         unreferenced_setters=None, inactive_inputs=None):
    domains = {}
    unresolved = []
    unreferenced = []
    inactive = []
    inactive_inputs = inactive_inputs or {}
    resolved = resolved or {}
    unreferenced_setters = unreferenced_setters or {}
    for line in routes.read_text(encoding="utf-8-sig").splitlines():
        source, signature, offset, operand = line.split("\t", 3)
        method = signature.partition("(")[0].split(" ", 1)[1]
        site = f"{method}@{offset}"
        if source == "needs tracing" and site in inactive_inputs:
            inactive.append(dict(method=method, offset=offset, evidence=inactive_inputs[site]))
            continue
        if site in resolved:
            method = site
        if method in resolved and source != "needs tracing":
            if not any(name.casefold() == source.casefold() for name, _, _, _ in resolved[method][1]):
                continue  # A literal outside this selector domain is covered by the direct-name report.
        if method == ACCESSORIES_IMAGE and source.casefold() != "cas_clothing_i_acc_r2":
            if source == "needs tracing":
                unresolved.append(dict(method=method, offset=offset, group_operand=operand.strip()))
            continue
        if source == "needs tracing" and method in unreferenced_setters:
            unreferenced.append(dict(method=method, offset=offset, evidence=unreferenced_setters[method]))
            continue
        pattern = DYNAMIC_PNG_DOMAINS.get(method)
        if pattern is None and method != TUTORIAL_IMAGES and method not in CATALOG_PNG_TABLES and method not in resolved:
            if source == "needs tracing":
                unresolved.append(dict(method=method, offset=offset, group_operand=operand.strip()))
            continue
        domain = domains.setdefault(method, dict(offsets=[]))
        if pattern is not None:
            domain["pattern"] = pattern
        domain["offsets"].append(offset)

    for method, domain in domains.items():
        intrinsic_keys = None
        if method == TUTORIAL_IMAGES and method not in resolved:
            pages = tutorial_pages(game)
            sources = [(name, base_png_key(name)) for name in sorted(pages.pop("BaseGame"))]
            domain.update(source="Tutorial.Tutorialettes.PageImage", product="BaseGame",
                          other_product_references={product: len(names) for product, names in sorted(pages.items())})
        elif method in CATALOG_PNG_TABLES:
            name, key = CATALOG_PNG_TABLES[method]
            domain.update(source=f"{name}.image", key=key_text(key))
            sources = [(name, base_png_key(name)) for name in sorted(catalog_image_names(game, key))]
        elif method in resolved:
            source, rows = resolved[method]
            domain["source"] = source
            sources = [(name, key) for name, key, _, _ in rows]
            intrinsic_keys = {key for _, key, intrinsic, _ in rows if intrinsic}
        else:
            pattern = re.compile(domain["pattern"], re.IGNORECASE)
            sources = [(name, key) for name, keys in sorted(by_name.items()) if pattern.fullmatch(name)
                       for key in sorted(keys)]
        candidates = [dict(name=name, key=key_text(key), state=standalone_state(key)) for name, key in sources]
        if method in resolved:
            for candidate, (_, _, _, product) in zip(candidates, resolved[method][1], strict=True):
                if product:
                    candidate["product"] = product
            domain["candidates"] = candidates
        domain["resources"] = Counter(row["state"] for row in candidates)
        domain["gaps"] = [row for row in candidates if row["state"] != "HD standalone"]
        if density_entry is not None and (method in INTRINSIC_PNG_DOMAINS or intrinsic_keys is not None):
            unmatched = [dict(name=name, key=key_text(key)) for name, key in sources
                         if (intrinsic_keys is None or key in intrinsic_keys)
                         and standalone_state(key) == "HD standalone" and not density_entry(key)]
            domain["density_table_gaps"] = unmatched
    return dict(domains=domains, unresolved=unresolved, unreferenced_stock_setters=unreferenced,
                inactive_stock_inputs=inactive)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, required=True)
    parser.add_argument("--install-manifest", type=Path, help="Use the packages and EXE from a recorded install")
    parser.add_argument("--search-installed-archives", action="store_true",
                        help="Locate missing PNG instances, alternate groups and deletion records in stock archives")
    parser.add_argument("--ui-package", type=Path, action="append", default=[])
    parser.add_argument("--atlas-package", type=Path, action="append", default=[])
    parser.add_argument("--managed-names", type=Path, required=True, help="managed PNG name and caller TSV")
    parser.add_argument("--managed-routes", type=Path, help="direct PNG factory call sites, including computed names")
    parser.add_argument("--tutorial-images", type=Path, help="stock tutorial parser output for base and expansion pages")
    parser.add_argument("--product-archive", type=Path, action="append", default=[],
                        help="additional stock product archive for traced nonzero-group PNGs, in load order")
    parser.add_argument("--cas-favorites", type=Path, help="CAS selector output from the stock managed assembly")
    parser.add_argument("--collection-icons", type=Path, help="collection icon selector output from the stock managed assembly")
    parser.add_argument("--scrapbook-icons", type=Path, help="scrapbook icon selector output from the stock managed assemblies")
    parser.add_argument("--cas-style-icons", type=Path, help="CAS style icon tables from the stock UI assembly")
    parser.add_argument("--travel-icons", type=Path, help="travel icon selectors from the stock gameplay assembly")
    parser.add_argument("--expansion-dialog-icons", type=Path, help="stock Time Almanac and Aptitude Test PNG selectors")
    parser.add_argument("--protest-icons", type=Path, help="stock protest topic and difficulty image requests")
    parser.add_argument("--simology-icons", type=Path, help="stock Simology age and zodiac image requests")
    parser.add_argument("--passport-icons", type=Path, help="stock passport challenge and page image requests")
    parser.add_argument("--window-images", type=Path, help="stock window image requests from traced callers")
    parser.add_argument("--edit-town-icons", type=Path, help="stock Edit Town lot image requests")
    parser.add_argument("--loading-world-images", type=Path, help="stock loading screen background requests")
    parser.add_argument("--profile-and-motive-images", type=Path, help="stock dating zodiac and motive tooltip keys")
    parser.add_argument("--xml-ui-images", type=Path, help="stock credits and shopping XML image requests")
    parser.add_argument("--picker-images", type=Path, help="stock producer inventory and traced picker images")
    parser.add_argument("--standalone-exe", type=Path, help="x86 executable to check for matching logical density entries")
    args = parser.parse_args()
    if args.install_manifest:
        manifest = json.loads(args.install_manifest.read_text(encoding="utf-8-sig"))
        packages = [Path(row["source"]) for row in sorted(manifest["packages"], key=lambda row: row["priority"])]
        args.ui_package = packages + args.ui_package
        args.atlas_package = packages + args.atlas_package
        if args.managed_routes and args.standalone_exe is None:
            args.standalone_exe = Path(manifest["exe"]["source"])
    if any((args.standalone_exe, args.tutorial_images, args.product_archive, args.cas_favorites, args.collection_icons, args.scrapbook_icons,
            args.cas_style_icons, args.travel_icons, args.expansion_dialog_icons,
            args.protest_icons, args.simology_icons, args.passport_icons,
            args.window_images, args.edit_town_icons, args.loading_world_images,
            args.profile_and_motive_images, args.xml_ui_images)) and not args.managed_routes:
        parser.error("selector and density reports require --managed-routes")

    with ExitStack() as stack:
        catalog, names = effective_resources(stack, stock_packages(args.game))
        selectors = json.loads(args.picker_images.read_text(encoding="utf-8-sig")) if args.picker_images else {}
        favorites = favorite_png_sources(args.game, args.cas_favorites) if args.cas_favorites else {}
        resolved = career_png_sources(args.game) if args.managed_routes else {}
        tutorials = json.loads(args.tutorial_images.read_text(encoding="utf-8-sig")) if args.tutorial_images else None
        if tutorials is not None:
            resolved[TUTORIAL_IMAGES] = tutorial_png_sources(tutorials)
        resolved.update({method: ("Stock CAS palette and favorite selectors", rows) for method, rows in favorites.items()})
        music_method = CAS_CHARACTER + "GetMusicIcon"
        if music_method in favorites:
            resolved[music_method] = ("Stock CAS favorite selectors and Stereo.Stations", favorites[music_method])
        if args.collection_icons:
            icons = json.loads(args.collection_icons.read_text(encoding="utf-8-sig"))
            rows = [(icon["name"], tuple(int(part, 16) for part in icon["key"].split(":")), False, "BaseGame")
                    for icon in icons]
            resolved[COLLECTION_ICONS] = ("Stock EditCollectionDialog icon table and key selector", rows)
        if args.scrapbook_icons:
            resolved.update(scrapbook_png_sources(args.scrapbook_icons))
        if args.cas_style_icons:
            resolved.update(cas_style_png_sources(args.cas_style_icons))
        if args.travel_icons:
            resolved.update(travel_png_sources(args.travel_icons))
        if args.expansion_dialog_icons:
            resolved.update(expansion_dialog_png_sources(args.expansion_dialog_icons))
        if args.protest_icons:
            resolved.update(protest_png_sources(args.protest_icons))
        if args.simology_icons:
            resolved.update(simology_png_sources(args.simology_icons))
        if args.edit_town_icons:
            resolved.update(edit_town_png_sources(args.edit_town_icons))
        if args.loading_world_images:
            resolved.update(loading_world_png_sources(args.loading_world_images))
        if args.profile_and_motive_images:
            resolved.update(profile_and_motive_png_sources(args.profile_and_motive_images))
        if args.xml_ui_images:
            resolved.update(xml_ui_png_sources(args.xml_ui_images))
        passport = json.loads(args.passport_icons.read_text(encoding="utf-8-sig")) if args.passport_icons else None
        if passport:
            resolved.update(passport_png_sources(passport))
        window_data = json.loads(args.window_images.read_text(encoding="utf-8-sig")) if args.window_images else None
        window_sources = window_png_sources(window_data) if window_data else {}
        resolved.update({method: window_sources[method] for method in WINDOW_AUDIT_DIRECT_ROUTES if method in window_sources})
        resolved.update(window_setter_source(selectors, window_data, window_sources))
        resolved.update(picker_header_source(selectors))
        resolved.update(picker_image_columns(args.game, selectors))
        resolved.update(picker_tab_source(selectors))
        product_keys = {key for _, sources in (resolved | window_sources).values() for _, key, _, _ in sources if key[1]}
        product_deltas = sorted(args.game.glob("GameData/Shared/DeltaPackages/*/*.package")) if product_keys else []
        for path in (*args.product_archive, *product_deltas):
            stream = stack.enter_context(path.open("rb"))
            for key, record in index(stream):
                if key in product_keys:
                    if record[2] == 0xffffffff:
                        catalog.pop(key, None)
                    else:
                        catalog[key] = stream, record
        layouts = package_resources(stack, [args.game / "Game/Bin/UI/UI.package", *args.ui_package], {LAYOUT, NAME_MAP})
        for key, record in layouts.items():
            if key[0] == NAME_MAP:
                names.update(read_names(resource(*record)))
        standalone = package_resources(stack, args.ui_package, {PNG})
        installed_atlas = package_resources(stack, args.atlas_package, {PNG, UITX})
        atlases = atlas_coverage(catalog, installed_atlas)
        by_name = defaultdict(set)
        for key in catalog:
            if key[0] == PNG and key[1] == 0 and key[2] in names:
                by_name[names[key[2]].casefold()].add(key)
        layout_states, managed_states = Counter(), Counter()
        unmapped = defaultdict(lambda: defaultdict(Counter))
        checked_pngs = {}
        layout_setter_hints = set()

        def standalone_state(key):
            if key not in checked_pngs:
                if key not in catalog:
                    state = "override without stock counterpart" if key in standalone else "missing source"
                elif key not in standalone:
                    state = "stock only"
                else:
                    stock = unpack_from(">II", read_page(catalog, key), 16)
                    pixels = unpack_from(">II", read_page(standalone, key), 16)
                    state = "HD standalone" if pixels == tuple(n * 2 for n in stock) else "unexpected size"
                checked_pngs[key] = state
            return checked_pngs[key]

        for key, record in layouts.items():
            if key[0] != LAYOUT:
                continue
            name = names.get(key[2], f"{key[2]:016x}")
            mapped = atlases.get((UITX, *key[1:]), {})
            xml = ET.fromstring(resource(*record))
            if "named_setters" in selectors:
                properties = {node.get("name", "").casefold() for node in xml.iter("prop")}
                classes = {node.get("cls", "").casefold() for node in xml.iter("object")}
                if "bgimage" in properties:
                    layout_setter_hints.add(PICKER_TABLE_BACKGROUND)
                if "shoppingcartentrycontroller" in classes or ("imagename" in properties
                        and any("cart" in cls or "shopping" in cls for cls in classes)):
                    layout_setter_hints.add(CART_NAMED_IMAGE)
            refs = defaultdict(Counter)
            for prop in xml.iter("prop"):
                for slot in prop.findall("value") or (prop,):
                    text = slot.get("key", "")
                    if slot.get("type") in ("image", "hitmask") and text.lower().startswith("2f7d0004:"):
                        key = tuple(int(part, 16) for part in text.split(":"))
                        refs[key][prop.get("name") or slot.get("type")] += 1
            for source, slots in refs.items():
                state = mapped.get(source) or standalone_state(source)
                layout_states[state] += 1
                if state not in ("HD atlas", "HD standalone"):
                    unmapped[(names.get(source[2]), key_text(source), state)][name].update(slots)

        missed_calls = defaultdict(set)
        for row in filter(None, set(args.managed_names.read_text(encoding="utf-8-sig").splitlines())):
            name, caller = row.split("\t", 1)
            keys = by_name[name.casefold()]
            state = standalone_state(next(iter(keys))) if len(keys) == 1 else "unresolved name"
            managed_states[state] += 1
            if state != "HD standalone":
                missed_calls[(name, state)].add(caller)

        density_entry = density_record_check(args.standalone_exe, standalone) if args.standalone_exe else None

        unreferenced = unreferenced_picker_setters(selectors, layout_setter_hints)
        dynamic = dynamic_png_coverage(
            args.game, args.managed_routes, by_name, standalone_state, density_entry, resolved,
            unreferenced, stock_notification_bullet_input(selectors),
        ) if args.managed_routes else None
        snapshots = memory_snapshot_coverage(args.game, standalone_state) if args.collection_icons else None
        tutorial_images = tutorial_image_coverage(tutorials, standalone_state) if tutorials is not None else None
        stamps = passport_stamp_coverage(passport, standalone_state) if passport else None
        window_images = window_png_coverage(window_sources, standalone_state, density_entry) if window_sources else None
        picker_images = {}
        if args.picker_images:
            picker_images["phone_picker"] = {
                role: picker_image_coverage(rows, standalone_state, density_entry if role == "tabs" else None)
                for role, rows in selectors["phone"].items()
            }
            if "telescope" in selectors:
                picker_images["telescope_picker"] = picker_image_coverage(selectors["telescope"], standalone_state)
            if "photography" in selectors:
                picker_images["photography_picker"] = {
                    role: picker_image_coverage(rows, standalone_state)
                    for role, rows in selectors["photography"].items()
                }
            if "skill_ratings" in selectors:
                picker_images["skill_rating_picker"] = {
                    role: picker_image_coverage(rows, standalone_state)
                    for role, rows in selectors["skill_ratings"].items()
                }

    layout_gaps = [dict(name=name, key=key, state=state, layouts=sorted(users), slots_by_layout=dict(users))
                   for (name, key, state), users in sorted(unmapped.items(), key=lambda row: row[0][1])]
    managed_gaps = [dict(name=name, state=state, callers=sorted(callers))
                    for (name, state), callers in sorted(missed_calls.items())]
    report = {
        "layouts": sum(key[0] == LAYOUT for key in layouts),
        "layout_references": layout_states,
        "managed_calls": managed_states,
        **({"dynamic_managed": dynamic} if dynamic is not None else {}),
        **({"memory_snapshots": snapshots} if snapshots is not None else {}),
        **({"tutorial_images": tutorial_images} if tutorial_images is not None else {}),
        **({"passport_stamps": stamps} if stamps is not None else {}),
        **({"window_images": window_images} if window_images is not None else {}),
        **picker_images,
        "layout_gaps": layout_gaps,
        "managed_gaps": managed_gaps,
    }
    if args.search_installed_archives:
        report["missing_archive_search"] = search_missing_pngs(args.game, layout_gaps, managed_gaps, dynamic)
    print(json.dumps(report, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
