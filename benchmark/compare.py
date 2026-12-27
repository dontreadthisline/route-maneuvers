"""Replay each route once. Send identical bytes to both instruction engines."""
import argparse
import csv
import http.client
import json
import math
import time
from pathlib import Path
from urllib.parse import urlsplit

root = Path(__file__).resolve().parent
parser = argparse.ArgumentParser()
parser.add_argument('--router', default='http://127.0.0.1:8401')
parser.add_argument('--maneuvers', default='http://127.0.0.1:8402')
parser.add_argument('--out', type=Path, default=root/'results')
parser.add_argument('--repeat', type=int, default=6)
args = parser.parse_args()
args.out.mkdir(exist_ok=True, parents=True)


def post(client, url, data):
    start = time.perf_counter_ns()
    client.request('POST', url, data, {'Content-Type': 'application/json'})
    response = client.getresponse()
    raw = response.read()
    elapsed = (time.perf_counter_ns() - start) / 1e6
    if response.status != 200:
        raise RuntimeError((url, response.status, raw[:200]))
    return raw, elapsed


def write(name, rows):
    with (args.out/name).open('w', newline='') as f:
        writer = csv.DictWriter(f, rows[0].keys(), lineterminator='\n')
        writer.writeheader()
        writer.writerows(rows)


def evaluate():
    router = http.client.HTTPConnection(urlsplit(args.router).netloc, timeout=60)
    service = http.client.HTTPConnection(urlsplit(args.maneuvers).netloc, timeout=20)
    routes, checks, times, failed = [], [], [], []
    cases = json.loads((root/'cases/cases.json').read_text()) + json.loads((root/'sample.json').read_text())
    algorithms = ['baseline', 'topology']
    for case in cases:
        key = case['id']
        try:
            raw, _ = post(router, '/api/route', json.dumps(case['request']).encode())
        except RuntimeError as error:
            if 'checks' in case or 'expansion limit reached' not in str(error):
                raise
            failed.append(key)
            continue
        props = [f['properties'] for f in json.loads(raw)['features']]
        ids = [p['osm_way_id'] for p in props]
        if 'way_ids' in case and ids != case['way_ids']:
            raise ValueError((key, 'route changed', ids))
        distance = sum(p['distance'] for p in props)
        row = dict(id=key, profile=case['request']['profile'], metres=distance, features=len(props), bytes=len(raw))
        answers = {}
        for rep in range(args.repeat+1):
            for algo in algorithms[::1 if rep%2 else -1]:
                res, ms = post(service, '/api/maneuvers'+('?algorithm=baseline' if algo=='baseline' else ''), raw)
                data = json.loads(res)
                assert data['algorithm'] == algo
                steps = data['maneuvers']
                if rep:
                    assert steps == answers[algo]
                    times.append(dict(id=key, rep=rep, algorithm=algo, ms=round(ms, 4)))
                    continue
                answers[algo] = steps
                assert steps[-1]['action']=='arrive' and sum(s['distance'] for s in steps)==distance, key
                covered = [i for s in steps[:-1] for i in range(s['first'], s['last']+1)]
                assert covered==list(range(len(props))), (key, covered, len(props))
                row[algo] = len(steps)
        routes.append(row)
        for c in case.get('checks', []):
            check = dict(id=key, index=c['index'], expected='/'.join(c['actions']), exit=c.get('exit_number',''))
            for algo, steps in answers.items():
                s = next((s for s in steps if s['first']==c['index']), {})
                action = s.get('action','none')
                ok = action in c['actions'] and ('exit_number' not in c or s.get('exit')==c['exit_number'])
                check.update({algo:action, algo+'_exit':s.get('exit',''), algo+'_ok':int(ok)})
                if not ok and algo=='topology':
                    print(key,c['index'],c['actions'],action,s.get('exit'),c['evidence'])
            checks.append(check)
    (args.out/'failures.json').write_text(json.dumps({'expansion limit reached': failed}, indent=2)+'\n')
    print('Expansion limit:',failed)
    write('routes.csv',routes)
    write('checks.csv',checks)
    write('timing.csv',times)
    print(len(routes),'routes',sum(r['metres'] for r in routes),'m',sum(r['features'] for r in routes),'segments')
    for algo in algorithms:
        t = sorted(x['ms'] for x in times if x['algorithm']==algo)
        print(algo, sum(r[algo] for r in routes),'steps',sum(c[algo+'_ok'] for c in checks),'/',len(checks),
              'checks passed, ms p50/p95',*[t[math.ceil(len(t)*p)-1] for p in (.5,.95)])

    if not all(c['topology_ok'] for c in checks):
        raise SystemExit('Topology regression')


if __name__=='__main__':
    evaluate()
