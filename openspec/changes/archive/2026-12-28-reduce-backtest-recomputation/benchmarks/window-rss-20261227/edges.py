"""Differential check. No production files are modified."""
from pathlib import Path
import json,os,subprocess
root=Path(os.environ['ROOT'])
app='app/backtest/application/backtest'
folder=Path(os.environ['TEMPROOT'])/'index_drop_exact'
overlay=json.loads((folder/'overlay.json').read_text())
src=(root/app/'runner.go').read_text()
lo=src.index('func indexReplayWindow(')
hi=src.index('\n}',lo)+2
fixture=folder/'edges_test.go'
fixture.write_text(Path('edges.go.txt').read_text()+'\n'+src[lo:hi].replace('func indexReplayWindow(','func oldIndex(')+'\n')
overlay['Replace'][str(root/app/'edges_test.go')]=str(fixture)
p=folder/'edges.json'
p.write_text(json.dumps(overlay))
subprocess.run(['go','test','-tags=integration,replaybench','-overlay',str(p),'-count=1','-v','-run',
    '^Test(DiagnosticOwnedWindows|ReplayWindowIndex|ReplayWindowHistoryLength|ReplayPricesDoNotLeakAcrossDaysOrWindows|ReplayHistoryRetainsPerStockBarsWithoutRetainingWindow|BarIndexReferencesSourceBarsWithoutCopyingValues)$','./'+app],cwd=root,check=True)
