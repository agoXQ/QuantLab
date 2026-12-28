set -e
python3 -B build.py meter_index_drop_exact meter_reuse index_reuse_exact
python3 -B observe.py meter_index_drop_exact:live2 meter_reuse:live3 index_reuse_exact:bounded1 meter_index_drop_exact:m3 
python3 -B observe.py candidate:tracep1a index_drop_exact:tracep1b index_drop_exact:tracep2b candidate:tracep2a candidate:tracep3a index_drop_exact:tracep3b index_drop_exact:tracep4b candidate:tracep4a candidate:tracep5a index_drop_exact:tracep5b
