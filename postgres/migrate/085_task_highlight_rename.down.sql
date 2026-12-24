ALTER TABLE task_highlight_revisions
    DROP CONSTRAINT task_highlight_revisions_task_short_id_fkey,
    ADD CONSTRAINT task_highlight_revisions_task_short_id_fkey
        FOREIGN KEY (task_short_id) REFERENCES tasks(short_id) ON DELETE CASCADE;
ALTER TABLE task_highlight_assignments
    DROP CONSTRAINT task_highlight_assignments_task_short_id_fkey,
    ADD CONSTRAINT task_highlight_assignments_task_short_id_fkey
        FOREIGN KEY (task_short_id) REFERENCES tasks(short_id) ON DELETE CASCADE;
