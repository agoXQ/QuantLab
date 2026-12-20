def next_step(current, restored, smoke):
    if not current or not restored:
        return 'stop'
    if smoke is None:
        return 'switch'
    return 'resume' if smoke else 'rollback'
