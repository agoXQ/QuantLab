"""Call sample() before switching, then check_new(before, 8081) and check_new(before).

Only the two local screen routes are used. The service may record compile logs.
"""

from http.client import HTTPConnection
import json


_FORMULA_DAY = "2026-12-18"
_FORMULA_CODES = ["600519", "600036"]
_FORMULA_PROFILE = "tdx_daily_v1"


def _formula_screen(port, expression, expected_status):
    paths = {8000: "/api/v1/formulas/screen", 8081: "/api/v1/formula/screen"}
    if port not in paths:
        raise ValueError("Expected local gateway (8000) or Formula (8081)")
    payload = {
        "formula_profile": _FORMULA_PROFILE,
        "formula": expression,
        "as_of_date": _FORMULA_DAY,
        "universe_filter": {"stock_codes": _FORMULA_CODES},
        "limit": len(_FORMULA_CODES),
    }
    conn = HTTPConnection("127.0.0.1", port, timeout=10)
    try:
        conn.request("POST", paths[port], json.dumps(payload),
                     {"Content-Type": "application/json"})
        response = conn.getresponse()
        if response.status != expected_status:
            raise RuntimeError(f"screen {port}: HTTP {response.status}, expected {expected_status}")
        result = json.loads(response.read())
    finally:
        conn.close()
    # Both endpoints serve a bare object. The gateway forwards the body unchanged.
    if not isinstance(result, dict):
        raise RuntimeError(f"screen {port}: expected a JSON object")
    return result


def sample(port=8000):
    """Return a JSON-serializable baseline, independent of port and filter row order."""
    expression = "MA(CLOSE,20) > 0"
    result = _formula_screen(port, expression, 200)
    if (result.get("formula_profile") != _FORMULA_PROFILE
            or result.get("plan_type") != "FILTER"
            or result.get("universe_size") != len(_FORMULA_CODES)
            or result.get("history_insufficient") or result.get("string_conversion_failed")):
        raise RuntimeError(f"screen {port}: unexpected profile, filter, pool or data quality")
    for name in ("formula_hash", "data_version"):
        if not isinstance(result.get(name), str) or not result[name].strip():
            raise RuntimeError(f"screen {port}: missing {name}")
    rows = result.get("items")
    if not isinstance(rows, list) or len(rows) != len(_FORMULA_CODES):
        raise RuntimeError(f"screen {port}: expected two matches")
    for row in rows:
        if (not isinstance(row, dict) or row.get("selected") is not True
                or row.get("stock_code") not in _FORMULA_CODES):
            raise RuntimeError(f"screen {port}: invalid selection")
    codes = sorted(row["stock_code"] for row in rows)
    if codes != sorted(_FORMULA_CODES):
        raise RuntimeError(f"screen {port}: duplicate stock")
    return {
        # screen validates the explicit day but does not echo it in the response.
        "requested_as_of_date": _FORMULA_DAY,
        "formula": expression,
        "formula_profile": result["formula_profile"],
        "formula_hash": result["formula_hash"],
        "data_version": result["data_version"],
        "daily_snapshot_id": result.get("daily_snapshot_id"),
        "universe_size": result["universe_size"],
        "stock_codes": codes,
    }


def check_new(before, port=8000):
    """Fail closed on a changed baseline or a missing MA diagnostic."""
    after = sample(port)
    if after != before:
        raise RuntimeError(f"screen {port}: sample or data version changed")
    result = _formula_screen(port, "CLOSE > MA(CLOSE,)", 400)
    message = result.get("error")
    expected = "[1000] MA 缺少第二个参数，请填写周期，例如 MA(CLOSE,20) (pos:17)"
    if not isinstance(message, str) or "[1004]" not in message or expected not in message:
        raise RuntimeError(f"screen {port}: missing MA period diagnostic at pos:17")
    return {"sample": after, "invalid_status": 400, "diagnostic": expected}
