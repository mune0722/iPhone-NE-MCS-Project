#!/usr/bin/env python3
"""jar の data/minecraft/recipe から RecipeDisplay 用の簡約データを生成する。
使い方: gen_recipe_displays.py <server.jar> <out.json.gz>"""
import gzip, json, sys, zipfile

CAT = {"building": 0, "redstone": 1, "equipment": 2, "misc": 3}
FURN = {"blocks": 5, "food": 4, "misc": 6}
BLAST = {"blocks": 7, "food": 8, "misc": 8}

def ing(x):
    if isinstance(x, list):
        return [i for e in x for i in ing(e)]
    return [x]

def main():
    z = zipfile.ZipFile(sys.argv[1])
    out = []
    for n in sorted(z.namelist()):
        if not (n.startswith("data/minecraft/recipe/") and n.endswith(".json")):
            continue
        j = json.loads(z.read(n))
        t = j["type"].removeprefix("minecraft:")
        rid = "minecraft:" + n[len("data/minecraft/recipe/"):-5]
        e = {"id": rid, "t": t, "g": j.get("group", ""), "n": j.get("show_notification", True)}
        res = j.get("result")
        if isinstance(res, dict) and "id" in res:
            e["r"] = [res["id"], res.get("count", 1)]
        elif isinstance(res, str):
            e["r"] = [res, 1]
        if t == "crafting_shaped":
            pat = j["pattern"]
            e["w"], e["h"] = len(pat[0]), len(pat)
            e["i"] = [None if c == " " else ing(j["key"][c]) for row in pat for c in row]
            e["c"] = CAT[j.get("category", "misc")]
        elif t == "crafting_shapeless":
            e["i"] = [ing(x) for x in j["ingredients"]]
            e["c"] = CAT[j.get("category", "misc")]
        elif t in ("smelting", "blasting", "smoking", "campfire_cooking"):
            e["i"] = [ing(j["ingredient"])]
            e["ck"] = j.get("cookingtime", {"smelting": 200, "blasting": 100, "smoking": 100, "campfire_cooking": 600}[t])
            e["xp"] = j.get("experience", 0.0)
            cat = j.get("category", "misc")
            e["c"] = {"smelting": FURN[cat], "blasting": BLAST[cat], "smoking": 9, "campfire_cooking": 12}[t]
        elif t == "stonecutting":
            e["i"] = [ing(j["ingredient"])]
            e["c"] = 10
        else:
            e = {"id": rid, "t": "other"}
        out.append(e)
    with gzip.open(sys.argv[2], "wt") as f:
        json.dump(out, f, separators=(",", ":"))
    print(len(out))

main()
