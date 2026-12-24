ALTER TABLE users ADD COLUMN is_teacher boolean NOT NULL DEFAULT false;

CREATE TABLE classes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    teacher_uuid uuid NOT NULL REFERENCES users(uuid) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    join_code text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX classes_teacher_uuid_idx ON classes (teacher_uuid);

CREATE TABLE class_members (
    class_id bigint NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    user_uuid uuid NOT NULL REFERENCES users(uuid) ON DELETE CASCADE,
    joined_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, user_uuid)
);
CREATE INDEX class_members_user_uuid_idx ON class_members (user_uuid);

CREATE TABLE class_tasks (
    class_id bigint NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    task_short_id text NOT NULL REFERENCES tasks(short_id) ON UPDATE CASCADE ON DELETE CASCADE,
    due_on date,
    assigned_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, task_short_id)
);
CREATE INDEX class_tasks_task_short_id_idx ON class_tasks (task_short_id);
