-- Renaming a task updates tasks.short_id, and every reference must follow it.
-- Migration 077 did this for the tables that existed then.
ALTER TABLE task_highlight_revisions
    DROP CONSTRAINT task_highlight_revisions_task_short_id_fkey,
    ADD CONSTRAINT task_highlight_revisions_task_short_id_fkey
        FOREIGN KEY (task_short_id) REFERENCES tasks(short_id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE task_highlight_assignments
    DROP CONSTRAINT task_highlight_assignments_task_short_id_fkey,
    ADD CONSTRAINT task_highlight_assignments_task_short_id_fkey
        FOREIGN KEY (task_short_id) REFERENCES tasks(short_id) ON UPDATE CASCADE ON DELETE CASCADE;
