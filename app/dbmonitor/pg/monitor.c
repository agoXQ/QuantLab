/* PG16 only. No query strings, parameters or plan text in shared memory. */
#include "postgres.h"
#include "fmgr.h"
#include "funcapi.h"
#include "miscadmin.h"
#include "access/parallel.h"
#include "access/xact.h"
#include "executor/executor.h"
#include "nodes/queryjumble.h"
#include "storage/ipc.h"
#include "storage/shmem.h"
#include "storage/lwlock.h"
#include "tcop/utility.h"
#include "utils/builtins.h"
#include "utils/acl.h"
#include "utils/timestamp.h"

PG_MODULE_MAGIC;
#define CAP 8192
typedef struct {
  uint64 seq, key;
  int64 at, us;
  Oid db;
  int kind;
} Event;
typedef struct {
  uint64 seq;
  pg_atomic_uint64 losses;
  Event ring[CAP];
} Stream;
static Stream *stream;
static int depth;
static shmem_request_hook_type request_prev;
static shmem_startup_hook_type startup_prev;
static ExecutorStart_hook_type start_prev;
static ExecutorRun_hook_type run_prev;
static ExecutorFinish_hook_type finish_prev;
static ExecutorEnd_hook_type end_prev;
static ProcessUtility_hook_type utility_prev;
static LWLock *guard;

static void request(void) {
  if (request_prev)
    request_prev();
  RequestAddinShmemSpace(MAXALIGN(sizeof(Stream)));
  RequestNamedLWLockTranche("ql_monitor", 1);
}
static void startup(void) {
  bool found;
  if (startup_prev)
    startup_prev();
  LWLockAcquire(AddinShmemInitLock, LW_EXCLUSIVE);
  stream = ShmemInitStruct("ql_monitor", sizeof(Stream), &found);
  if (!found) {
    stream->seq = 0;
    pg_atomic_init_u64(&stream->losses, 0);
  }
  guard = &GetNamedLWLockTranche("ql_monitor")[0].lock;
  LWLockRelease(AddinShmemInitLock);
}
static int64 wall_us(void) {
  return GetCurrentTimestamp() +
         (int64)(POSTGRES_EPOCH_JDATE - UNIX_EPOCH_JDATE) * USECS_PER_DAY;
}
static void record_event(uint64 key, int kind, int64 us) {
  if (us < 1000000 || IsParallelWorker() || !stream)
    return;
  if (IsTransactionState() && GetUserId() == get_role_oid("ql_monitor", true))
    return;
  if (!key || !LWLockConditionalAcquire(guard, LW_EXCLUSIVE)) {
    pg_atomic_fetch_add_u64(&stream->losses, 1);
    return;
  }
  uint64 seq = ++stream->seq;
  stream->ring[seq % CAP] =
      (Event){seq, key, wall_us(), us, MyDatabaseId, kind};
  LWLockRelease(guard);
}
static void begin_query(QueryDesc *q, int flags) {
  if (start_prev)
    start_prev(q, flags);
  else
    standard_ExecutorStart(q, flags);
  if (!depth && !q->totaltime && !(flags & EXEC_FLAG_EXPLAIN_ONLY)) {
    MemoryContext old = MemoryContextSwitchTo(q->estate->es_query_cxt);
    q->totaltime = InstrAlloc(1, INSTRUMENT_TIMER, false);
    MemoryContextSwitchTo(old);
  }
}
static void run_query(QueryDesc *q, ScanDirection dir, uint64 n, bool once) {
  depth++;
  PG_TRY();
  {
    if (run_prev)
      run_prev(q, dir, n, once);
    else
      standard_ExecutorRun(q, dir, n, once);
  }
  PG_FINALLY();
  {
    depth--;
  }
  PG_END_TRY();
}
static void finish_query(QueryDesc *q) {
  depth++;
  PG_TRY();
  {
    if (finish_prev)
      finish_prev(q);
    else
      standard_ExecutorFinish(q);
  }
  PG_FINALLY();
  {
    depth--;
  }
  PG_END_TRY();
}
static void end_query(QueryDesc *q) {
  int64 us = 0;
  uint64 key = q->plannedstmt->queryId;
  int kind = q->operation;
  if (!depth && q->totaltime) {
    InstrEndLoop(q->totaltime);
    us = (int64)(q->totaltime->total * 1000000);
  }
  if (end_prev)
    end_prev(q);
  else
    standard_ExecutorEnd(q);
  if (us)
    record_event(key, kind, us);
}
static void utility(PlannedStmt *p, const char *s, bool ro,
                    ProcessUtilityContext ctx, ParamListInfo params,
                    QueryEnvironment *env, DestReceiver *dest,
                    QueryCompletion *qc) {
  instr_time t, elapsed;
  uint64 key = p->queryId;
  bool track = !depth && !IsA(p->utilityStmt, ExecuteStmt) &&
               !IsA(p->utilityStmt, FetchStmt);
  INSTR_TIME_SET_CURRENT(t);
  if (track)
    depth++;
  PG_TRY();
  {
    if (utility_prev)
      utility_prev(p, s, ro, ctx, params, env, dest, qc);
    else
      standard_ProcessUtility(p, s, ro, ctx, params, env, dest, qc);
  }
  PG_FINALLY();
  {
    if (track)
      depth--;
  }
  PG_END_TRY();
  if (track) {
    INSTR_TIME_SET_CURRENT(elapsed);
    INSTR_TIME_SUBTRACT(elapsed, t);
    record_event(key, 0, INSTR_TIME_GET_MICROSEC(elapsed));
  }
}
void _PG_init(void) {
  if (!process_shared_preload_libraries_in_progress)
    elog(ERROR, "ql_monitor requires shared_preload_libraries");
  EnableQueryId();
  request_prev = shmem_request_hook;
  shmem_request_hook = request;
  startup_prev = shmem_startup_hook;
  shmem_startup_hook = startup;
  start_prev = ExecutorStart_hook;
  ExecutorStart_hook = begin_query;
  run_prev = ExecutorRun_hook;
  ExecutorRun_hook = run_query;
  finish_prev = ExecutorFinish_hook;
  ExecutorFinish_hook = finish_query;
  end_prev = ExecutorEnd_hook;
  ExecutorEnd_hook = end_query;
  utility_prev = ProcessUtility_hook;
  ProcessUtility_hook = utility;
}
PG_FUNCTION_INFO_V1(ql_events);
Datum ql_events(PG_FUNCTION_ARGS) {
  ReturnSetInfo *rs = (ReturnSetInfo *)fcinfo->resultinfo;
  uint64 since = PG_GETARG_INT64(0);
  Event local[8];
  Event *copy = local;
  int count = 0;
  InitMaterializedSRF(fcinfo, MAT_SRF_USE_EXPECTED_DESC);
  LWLockAcquire(guard, LW_SHARED);
  /* Empty and small polls need no heap buffer. If backlogged, allocate
   * outside the lock and take a fresh snapshot after reacquiring it. */
  if (since > stream->seq)
    since = 0;
  if (stream->seq - since > lengthof(local)) {
    LWLockRelease(guard);
    copy = palloc(sizeof(Event) * CAP);
    LWLockAcquire(guard, LW_SHARED);
  }
  uint64 high = stream->seq;
  uint64 losses = pg_atomic_read_u64(&stream->losses);
  if (high - since > CAP) {
    since = high - CAP;
    losses = UINT64_MAX;
  }
  for (uint64 i = since + 1; i <= high; i++) {
    Event *e = &stream->ring[i % CAP];
    if (e->db == MyDatabaseId)
      copy[count++] = *e;
  }
  int64 now = wall_us();
  LWLockRelease(guard);
  for (int i = 0; i <= count; i++) {
    Event e = i < count ? copy[i] : (Event){high, 0, now, 0, 0, 0};
    char *row = psprintf(
        "[\"%lld\",%llu,%lld,\"%llu\",%lld,%llu]", (long long)PgStartTime,
        (unsigned long long)e.seq, (long long)e.at, (unsigned long long)e.key,
        (long long)e.us, (unsigned long long)(i < count ? e.kind : losses));
    Datum value = CStringGetTextDatum(row);
    bool isnull = false;
    tuplestore_putvalues(rs->setResult, rs->setDesc, &value, &isnull);
  }
  return (Datum)0;
}
