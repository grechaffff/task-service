-- 1. Пользователи
CREATE TABLE IF NOT EXISTS users (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    email         VARCHAR(255)    NOT NULL,
    password_hash VARCHAR(255)    NOT NULL,
    name          VARCHAR(255)    NOT NULL,
    created_at    TIMESTAMP       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_users_email (email)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 2. Команды
CREATE TABLE IF NOT EXISTS teams (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    name       VARCHAR(255)    NOT NULL,
    created_by BIGINT UNSIGNED NOT NULL,
    created_at TIMESTAMP       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    -- связь 1: teams.created_by -> users.id
    CONSTRAINT fk_teams_created_by FOREIGN KEY (created_by) REFERENCES users (id),
    KEY idx_teams_created_by (created_by)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 3. Связь пользователь <-> команда (многие-ко-многим) + роль
CREATE TABLE IF NOT EXISTS team_members (
    id        BIGINT UNSIGNED                       NOT NULL AUTO_INCREMENT,
    team_id   BIGINT UNSIGNED                       NOT NULL,
    user_id   BIGINT UNSIGNED                       NOT NULL,
    role      ENUM('owner','admin','member')        NOT NULL DEFAULT 'member',
    created_at TIMESTAMP                            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    -- связь 2: team_members.user_id -> users.id
    CONSTRAINT fk_tm_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    -- связь 3: team_members.team_id -> teams.id
    CONSTRAINT fk_tm_team FOREIGN KEY (team_id) REFERENCES teams (id) ON DELETE CASCADE,
    UNIQUE KEY uq_team_user (team_id, user_id),
    KEY idx_tm_user (user_id),
    KEY idx_tm_team (team_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 4. Задачи
CREATE TABLE IF NOT EXISTS tasks (
    id          BIGINT UNSIGNED                          NOT NULL AUTO_INCREMENT,
    team_id     BIGINT UNSIGNED                          NOT NULL,
    title       VARCHAR(255)                             NOT NULL,
    description TEXT                                     NULL,
    status      ENUM('todo','in_progress','done')        NOT NULL DEFAULT 'todo',
    assignee_id BIGINT UNSIGNED                          NULL,
    created_by  BIGINT UNSIGNED                          NOT NULL,
    created_at  TIMESTAMP                                NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP                                NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    -- связь 5: tasks.team_id -> teams.id
    CONSTRAINT fk_tasks_team FOREIGN KEY (team_id) REFERENCES teams (id) ON DELETE CASCADE,
    -- связь 4: tasks.assignee_id -> users.id
    CONSTRAINT fk_tasks_assignee FOREIGN KEY (assignee_id) REFERENCES users (id) ON DELETE SET NULL,
    -- связь 6: tasks.created_by -> users.id
    CONSTRAINT fk_tasks_created_by FOREIGN KEY (created_by) REFERENCES users (id),
    -- индексы под фильтрацию GET /tasks?team_id=&status=&assignee_id=
    KEY idx_tasks_team_status (team_id, status),
    KEY idx_tasks_assignee (assignee_id),
    -- индекс под топ-3 пользователя по созданным задачам за месяц
    KEY idx_tasks_team_creator_created (team_id, created_by, created_at),
    -- индекс под подсчёт done за 7 дней
    KEY idx_tasks_team_status_updated (team_id, status, updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 5. История изменений задач (аудит)
CREATE TABLE IF NOT EXISTS task_history (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    task_id       BIGINT UNSIGNED NOT NULL,
    changed_by    BIGINT UNSIGNED NOT NULL,
    field_changed VARCHAR(64)     NOT NULL,
    old_value     TEXT            NULL,
    new_value     TEXT            NULL,
    changed_at    TIMESTAMP       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    -- связь 7: task_history.task_id -> tasks.id
    CONSTRAINT fk_th_task FOREIGN KEY (task_id) REFERENCES tasks (id) ON DELETE CASCADE,
    -- связь 8: task_history.changed_by -> users.id
    CONSTRAINT fk_th_user FOREIGN KEY (changed_by) REFERENCES users (id),
    KEY idx_th_task (task_id, changed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 6. Комментарии к задачам
CREATE TABLE IF NOT EXISTS task_comments (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    task_id    BIGINT UNSIGNED NOT NULL,
    user_id    BIGINT UNSIGNED NOT NULL,
    content    TEXT            NOT NULL,
    created_at TIMESTAMP       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    -- связь 9: task_comments.task_id -> tasks.id
    CONSTRAINT fk_tc_task FOREIGN KEY (task_id) REFERENCES tasks (id) ON DELETE CASCADE,
    -- связь 10: task_comments.user_id -> users.id
    CONSTRAINT fk_tc_user FOREIGN KEY (user_id) REFERENCES users (id),
    KEY idx_tc_task (task_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
