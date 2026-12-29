#!/bin/sh
set -eu
cd /private/tmp/qlq-redesign-fe-bef2999a20-test-01
export EVIDENCE=/private/tmp/qlq-r4-training
export TMPDIR="$EVIDENCE"
export TRAINING_URL=http://127.0.0.1:5246
export TRAINING_SCREEN="$EVIDENCE/screens/panes-"
LOG="$EVIDENCE/commands.log"
echo 'sh /private/tmp/qlq-r4-training/browser.sh' >> "$LOG"
echo 'Vite API, configLoader=runner, cacheDir=$EVIDENCE/vite, host=127.0.0.1, port=5246, strictPort=true' >> "$LOG"
node --input-type=module - > "$EVIDENCE/vite.log" 2>&1 <<'JS' &
import {createServer} from 'vite';
globalThis.__dirname = process.cwd();
const server = await createServer({
  configLoader:'runner', cacheDir:process.env.EVIDENCE+'/vite',
  server:{host:'127.0.0.1',port:5246, strictPort:true, fs:{allow:[process.cwd(),process.env.EVIDENCE+'/vite']}}
});
await server.listen();
console.log("VITE_READY");
process.on('SIGTERM', async()=>{await server.close();console.log('VITE_CLOSED');process.exit(0)});
JS
pid=$!
stop_vite() {
  if kill -0 "$pid" 2>/dev/null; then
    kill "$pid"
    wait "$pid" || :
    echo "Stopped Vite" >> "$LOG"
  fi
}
trap stop_vite EXIT
for i in $(seq 1 30); do
  if grep -q VITE_READY "$EVIDENCE/vite.log"; then break; fi
  if ! kill -0 "$pid" 2>/dev/null; then cat "$EVIDENCE/vite.log"; exit 2; fi
  sleep 1
done
grep -q VITE_READY "$EVIDENCE/vite.log"
echo 'TRAINING_URL=http://127.0.0.1:5246, TRAINING_SCREEN=$EVIDENCE/screens/panes-, TMPDIR=$EVIDENCE' >> "$LOG"
status=0
for suite in workspace quote panes; do
  script=scripts/training-$suite.browser.cjs
  echo "node --require /private/tmp/qlq-r4-training/redirect-screens.cjs $script" >> "$LOG"
  code=0
  node --require "$EVIDENCE/redirect-screens.cjs" "$script" > "$EVIDENCE/$suite.log" 2>&1 || code=$?
  if [ "$code" -ne 0 ]; then status=1; fi
  echo "$suite exit $code" >> "$LOG"
  echo "$suite exit $code"
  tail -8 "$EVIDENCE/$suite.log"
done
exit "$status"
