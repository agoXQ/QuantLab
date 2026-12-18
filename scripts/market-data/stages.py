"""Verify redacted research previews before paired private runs."""
def pair(previews):
    if len(previews)!=2:
        return False
    for x,(strategy,version) in zip(previews,[("11","15"),("13","17")]):
        if not (x.get("can_submit") is True and x.get("capital")==100000 and
                (x.get("strategy_id"),x.get("version_id"))==(strategy,version) and
                x.get("data_quality_mode")=="research" and x.get("task_count")==1 and
                x.get("requested_universe_count",0)>=5000 and x.get("universe_count",0)>0 and
                x["requested_universe_count"]==x["universe_count"]+x.get("excluded_count",-1) and
                (x.get("start"),x.get("end")) in [("2020-01-01","2020-01-31"),("2025-12-01","2025-12-31")]):
            return False
    a,b=previews
    return bool(a.get("universe_digest")) and all(a.get(k)==b.get(k) for k in
         ("start","end","requested_universe_count","universe_count","universe_digest","excluded_count"))
