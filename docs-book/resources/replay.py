"""回放随书的三份道路样本。只向本机指引服务发送请求。"""
import argparse
from copy import deepcopy
import json
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import ProxyHandler, Request, build_opener

ROOT = Path(__file__).resolve().parent
HTTP = build_opener(ProxyHandler({}))


def load(name):
    return json.loads((ROOT / (name + ".json")).read_text(encoding="utf-8"))


def send(url, route, mode="", status=200):
    target = url + ("?algorithm=" + mode if mode else "")
    body = json.dumps(route, ensure_ascii=False).encode()
    request = Request(target, body, {"Content-Type": "application/json"})
    try:
        response = HTTP.open(request, timeout=15)
    except HTTPError as err:
        response = err
    with response:
        result = json.load(response)
        assert response.status == status, (response.status, result)
    if status != 200:
        return
    sections = route["features"]
    expected = mode or ("topology" if any(
        f["properties"].get("nav") is not None for f in sections) else "baseline")
    assert result["algorithm"] == expected and result["locale"] == "zh-CN"
    steps = result["maneuvers"]
    end = steps[-1]
    assert (end["action"], end["first"], end["last"], end["distance"]) == (
        "arrive", -1, -1, 0)
    start = 0
    for step in steps[:-1]:
        stop = step["last"] + 1
        assert step["first"] == start < stop <= len(sections)
        assert step["distance"] == sum(
            f["properties"]["distance"] for f in sections[start:stop])
        start = stop
    assert start == len(sections)
    return {step["first"]: step for step in steps[:-1]}


def main(url):
    cases = [
        ("shramp-1-0", "keepRight", 112, "靠右行驶"),
        ("bjramp-0-0", "exitRight", 77, "从右侧出口驶出"),
        ("bjround-1-3", "roundabout", 118, "进入环岛，从第3个出口驶出"),
    ]
    for name, action, distance, instruction in cases:
        route = load(name)
        guided = send(url, route)
        base = send(url, route, "baseline")
        target = guided[2]
        assert (target["action"], target["distance"], target["instruction"]) == (
            action, distance, instruction)
        if action == "roundabout":
            assert target["exit"] == 3 and target["last"] == 5
            assert guided[6]["action"] == "exitRoundabout"
            assert base[2]["distance"] == 82 and base[5]["distance"] == 36
        else:
            assert 2 not in base
        print(name, instruction, distance, "m")
        missing = deepcopy(route)
        del missing["features"][0]["properties"]["nav"]
        send(url, missing, status=422)
        assert send(url, missing, "baseline") == base
        for f in missing["features"]:
            f["properties"].pop("nav", None)
        assert send(url, missing) == base
        send(url, missing, "topology", status=422)

    shanghai = load("shramp-1-0")
    shanghai["features"][2]["properties"]["nav"]["alternatives"][0]["highway"] = "motorway"
    changed = send(url, shanghai)[2]
    assert changed["action"] == "exitRight" and changed["distance"] == 112
    assert changed["instruction"] == "从右侧出口驶出"
    print("沪芦高速，左支改为主线", changed["instruction"])

    ring = load("bjround-1-3")
    for segment, number in [(3, 2), (5, 1)]:
        ring["features"][segment]["properties"]["nav"]["alternatives"] = []
        changed = send(url, ring)[2]
        assert changed["exit"] == number and changed["distance"] == 118
        assert changed["instruction"] == f"进入环岛，从第{number}个出口驶出"
        print(f"再删除段 {segment} 备选", changed["instruction"])
    del ring["features"][6:]
    ring.pop("metadata", None)
    changed = send(url, ring)[2]
    assert "exit" not in changed and changed["instruction"] == "进入环岛"
    print("截断至段 5 末端", changed["instruction"])


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("请启用 Python 的 assert 检查")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", default=8402, type=int)
    args = parser.parse_args()
    main(f"http://127.0.0.1:{args.port}/api/maneuvers")
