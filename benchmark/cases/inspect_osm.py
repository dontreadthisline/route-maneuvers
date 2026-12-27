"""Print incident roads directly from the extract and original OSM PBF.

No maneuver service, route service or router code is used in this audit.
"""
import argparse
import json
from pathlib import Path

import numpy as np
import osmium


def inspect(cases, folder, pbf):
    def load(key):
        return np.load(folder / (key + ".npy"), mmap_mode="r")

    way_index = load("way_osm_id")
    way_ptr = load("way_nodes_ptr")
    nodes = load("way_nodes_data")
    node_ptr = load("node_ways_ptr")
    ways = load("node_ways_data")
    loc = load("node_in_way_data")
    drivable = load("way_car")
    one_way = load("way_oneway_car")
    reverse = load("way_oneway_reverse")
    passable = load("node_car")
    x, y = load("node_lng"), load("node_lat")

    def arms(node, previous):
        for i in range(node_ptr[node], node_ptr[node + 1]):
            way = int(ways[i])
            if not drivable[way]:
                continue
            j = int(way_ptr[way]) + int(loc[i])
            for k in (-1, 1):
                if one_way[way] and reverse[way] != (k < 0):
                    continue
                if not way_ptr[way] <= j + k < way_ptr[way + 1]:
                    continue
                target = int(nodes[j + k])
                if not passable[target] or target in (node, previous):
                    continue
                yield int(way_index[way]), target

    audit, wanted = {}, set()
    for c in cases:
        node, previous = c["entry_node"], c["previous_node"]
        assert [float(x[node]), float(y[node])] == c["entry_at"], "wrong extract"
        seq = c["way_ids"]
        wanted.update(seq[1:-1])
        junctions = []
        for selected in seq[2:-1]:
            options = list(arms(node, previous))
            match = [dst for w, dst in options if w == selected]
            assert len(match) == 1, (c["id"], node, selected, options)
            wanted.update(w for w, _ in options)
            junctions.append((node, selected, options))
            previous, node = node, match[0]
        audit[c["id"]] = junctions

    source = osmium.FileProcessor(str(pbf), osmium.osm.WAY)
    tags = {}
    for w in source.with_filter(osmium.filter.IdFilter(sorted(wanted))):
        keys = ("highway", "name", "junction", "oneway", "ref", "lanes", "destination", "destination:ref")
        tags[w.id] = {k: w.tags[k] for k in keys if k in w.tags}
    assert tags.keys() == wanted, "PBF does not contain all referenced ways"

    for case in cases:
        seq = case["way_ids"]
        print(case["id"], "in", seq[1], tags[seq[1]])
        count = 0
        for node, selected, options in audit[case["id"]]:
            print(" junction", node)
            for way, dest in options:
                print("  *" if way == selected else "   ", way, "to", dest, tags[way])
            if "round" in case["id"]:
                if any(tags[w].get("junction") != "roundabout" for w, _ in options):
                    count += 1
        if "round" in case["id"]:
            assert tags[seq[1]].get("junction") != "roundabout"
            assert all(tags[w].get("junction") == "roundabout" for w in seq[2:-2])
            assert tags[seq[-2]].get("junction") != "roundabout"
            assert count == case["checks"][0]["exit_number"]
        options = audit[case["id"]][0][-1]
        action = case["checks"][0]["actions"][0]
        if action in ("keepLeft", "keepRight"):
            assert len(options) == 2
            assert len({tags[w]["highway"] for w, _ in options}) == 1
        if action == "exitRight":
            assert tags[seq[1]]["highway"] == "motorway"
            assert tags[seq[2]]["highway"] == "motorway_link"
            assert any(tags[w]["highway"] == "motorway" for w, _ in options)
        if "bend" in case["id"]:
            assert len(audit[case["id"]][0][-1]) == 1
            assert tags[seq[1]]["name"] == tags[seq[2]]["name"]


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("extract", type=Path)
    parser.add_argument("pbf", type=Path)
    args = parser.parse_args()
    records = json.loads(Path(__file__).with_name("cases.json").read_text())
    inspect(records, args.extract, args.pbf)
