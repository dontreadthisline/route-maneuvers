#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../docs-book"
"${QUARTO_BIN:-quarto}" render
python3 - <<'PY'
import json
import re
from pathlib import Path
from urllib.parse import unquote

root = Path('book')
expected = {p.with_suffix('.html').name for p in Path('.').glob('*.qmd')}
if len(expected) != 9 or {p.name for p in root.glob('*.html')} != expected:
    raise SystemExit("页面清单与封面、八讲不符")
ids = {}
for name in expected:
    html = (root / name).read_text()
    ids[name] = set(re.findall(r'\bid="([^"]+)"', html))
    if '<svg' not in html or re.search(r'(?:src|href)="https?://(?:cdn|unpkg|jsdelivr)', html):
        raise SystemExit(f"{name} 插图缺失或引用外部 CDN")
entries = json.loads((root / 'search.json').read_text())
indexed = set()
for row in entries:
    name, _, fragment = row['href'].partition('#')
    name = name.removeprefix('./')
    if name not in ids or (fragment and unquote(fragment) not in ids[name]):
        raise SystemExit(f"无效搜索目标 {row['href']}")
    indexed.add(name)
if expected != indexed:
    raise SystemExit(f"搜索缺页 {expected - indexed}")
lib = Path('resources/libs/katex')
for p in (lib / 'katex.min.js', lib / 'katex.min.css', lib / 'LICENSE.txt',
          lib / 'fonts/OFL.txt', *(lib / 'fonts').glob('*.woff2')):
    if not p.stat().st_size or p.read_bytes() != (root / p).read_bytes():
        raise SystemExit(f"资源错误 {p}")
print(f"已核验 {len(ids)} 页、{len(entries)} 个搜索目标、插图和本地 KaTeX 资源")
PY
