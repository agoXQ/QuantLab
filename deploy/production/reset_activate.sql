-- Apply only through a separately authorized release. Bind the reviewed file
-- as a literal in the psql variable manifest, retaining the final LF.
-- expected_revision prevents overwriting another operator's decision.
BEGIN;
SET LOCAL lock_timeout='3s';
CREATE TEMP TABLE reset_input ON COMMIT DROP AS
 SELECT :'manifest'::text AS raw, :'expected_revision'::bigint AS expected;
DO $$
DECLARE
    cfg reset_input;
    ids bigint[];
    doc jsonb;
BEGIN
    SELECT * INTO STRICT cfg FROM reset_input;
    doc := cfg.raw::jsonb;
    SELECT array_agg(id::bigint ORDER BY id::bigint) INTO ids
    FROM jsonb_array_elements_text(doc->'protected_ids') AS entry(id);
    IF (doc->>'version') IS DISTINCT FROM '1'
       OR (doc->>'sources_digest' ~ '^[0-9a-f]{64}$') IS NOT TRUE
       OR ids[1] IS DISTINCT FROM 1 OR to_jsonb(ids) IS DISTINCT FROM doc->'protected_ids'
       OR cardinality(ids) <> (SELECT count(DISTINCT id) FROM unnest(ids) id)
       THEN RAISE EXCEPTION 'invalid reset manifest'; END IF;
    UPDATE auth_reset_policy
    SET enabled=true, protected_ids=ids, config_digest=encode(sha256(convert_to(cfg.raw,'UTF8')),'hex')
    WHERE singleton AND revision=cfg.expected AND NOT enabled;
    IF NOT FOUND THEN RAISE EXCEPTION 'policy changed or still enabled'; END IF;
END $$;
COMMIT;
