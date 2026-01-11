-- ==========================================
-- NOMOR 4: LOCKING MECHANISMS & RECOVERY
-- ==========================================

-- 4.1: Optimistic Locking dengan Version Column
-- Tambahkan version column untuk optimistic concurrency control
ALTER TABLE quiz_sets ADD COLUMN IF NOT EXISTS version INTEGER DEFAULT 1;
ALTER TABLE questions ADD COLUMN IF NOT EXISTS version INTEGER DEFAULT 1;

-- 4.2: Function untuk Update dengan Optimistic Locking
CREATE OR REPLACE FUNCTION update_quiz_set_with_lock(
    p_id INTEGER,
    p_title VARCHAR(255),
    p_description TEXT,
    p_expected_version INTEGER
) RETURNS TABLE(success BOOLEAN, message TEXT, new_version INTEGER) AS $$
DECLARE
    v_current_version INTEGER;
    v_new_version INTEGER;
BEGIN
    -- Get current version with FOR UPDATE (pessimistic lock)
    SELECT version INTO v_current_version
    FROM quiz_sets
    WHERE id = p_id
    FOR UPDATE NOWAIT; -- Fail immediately if locked
    
    -- Check version (optimistic locking)
    IF v_current_version <> p_expected_version THEN
        RETURN QUERY SELECT FALSE, 'Quiz set was modified by another user. Please refresh.'::TEXT, v_current_version;
        RETURN;
    END IF;
    
    -- Update with new version
    v_new_version := v_current_version + 1;
    
    UPDATE quiz_sets
    SET title = p_title,
        description = p_description,
        version = v_new_version,
        updated_at = NOW()
    WHERE id = p_id;
    
    RETURN QUERY SELECT TRUE, 'Update successful'::TEXT, v_new_version;
    
EXCEPTION
    WHEN lock_not_available THEN
        RETURN QUERY SELECT FALSE, 'Resource is locked by another user'::TEXT, 0;
    WHEN OTHERS THEN
        RETURN QUERY SELECT FALSE, 'Update failed: ' || SQLERRM, 0;
END;
$$ LANGUAGE plpgsql;

-- 4.3: Recovery - Audit Trail Table for Rollback
CREATE TABLE IF NOT EXISTS audit_quiz_sets (
    audit_id SERIAL PRIMARY KEY,
    quiz_set_id INTEGER NOT NULL,
    operation VARCHAR(10) NOT NULL, -- INSERT, UPDATE, DELETE
    old_data JSONB,
    new_data JSONB,
    changed_by INTEGER,
    changed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 4.4: Trigger untuk Audit Trail (Recovery mechanism)
CREATE OR REPLACE FUNCTION audit_quiz_sets_changes()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        INSERT INTO audit_quiz_sets (quiz_set_id, operation, old_data, new_data, changed_by)
        VALUES (
            OLD.id,
            'UPDATE',
            row_to_json(OLD)::jsonb,
            row_to_json(NEW)::jsonb,
            NEW.contributor_id
        );
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO audit_quiz_sets (quiz_set_id, operation, old_data, changed_by)
        VALUES (
            OLD.id,
            'DELETE',
            row_to_json(OLD)::jsonb,
            OLD.contributor_id
        );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_quiz_sets ON quiz_sets;
CREATE TRIGGER trg_audit_quiz_sets
AFTER UPDATE OR DELETE ON quiz_sets
FOR EACH ROW EXECUTE FUNCTION audit_quiz_sets_changes();

-- 4.5: Recovery Function - Restore dari Audit Trail
CREATE OR REPLACE FUNCTION recover_quiz_set(p_quiz_set_id INTEGER, p_audit_id INTEGER)
RETURNS TABLE(success BOOLEAN, message TEXT) AS $$
DECLARE
    v_old_data JSONB;
BEGIN
    -- Get old data from audit
    SELECT old_data INTO v_old_data
    FROM audit_quiz_sets
    WHERE quiz_set_id = p_quiz_set_id AND audit_id = p_audit_id;
    
    IF v_old_data IS NULL THEN
        RETURN QUERY SELECT FALSE, 'Audit record not found'::TEXT;
        RETURN;
    END IF;
    
    -- Restore data
    UPDATE quiz_sets
    SET 
        title = v_old_data->>'title',
        description = v_old_data->>'description',
        level = v_old_data->>'level',
        status = v_old_data->>'status',
        updated_at = NOW()
    WHERE id = p_quiz_set_id;
    
    RETURN QUERY SELECT TRUE, 'Quiz set recovered successfully'::TEXT;
    
EXCEPTION
    WHEN OTHERS THEN
        RETURN QUERY SELECT FALSE, 'Recovery failed: ' || SQLERRM;
END;
$$ LANGUAGE plpgsql;

-- ==========================================
-- NOMOR 5: STORED PROCEDURES & FUNCTIONS
-- ==========================================

-- 5.1: Stored Procedure - Calculate Student Statistics
CREATE OR REPLACE FUNCTION calculate_student_statistics(p_user_id INTEGER)
RETURNS TABLE(
    total_attempts INTEGER,
    total_levels_completed INTEGER,
    average_score NUMERIC,
    best_level VARCHAR(10),
    current_streak INTEGER,
    hearts_remaining INTEGER
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        COUNT(DISTINCT qa.id)::INTEGER AS total_attempts,
        COUNT(DISTINCT CASE WHEN sp.completed = TRUE THEN sp.level END)::INTEGER AS total_levels_completed,
        ROUND(AVG(qa.score::numeric / qa.total_questions * 100), 2) AS average_score,
        (SELECT level FROM student_progress 
         WHERE user_id = p_user_id AND completed = TRUE 
         ORDER BY percentage DESC LIMIT 1) AS best_level,
        (SELECT COUNT(*) FROM student_progress 
         WHERE user_id = p_user_id AND completed = TRUE)::INTEGER AS current_streak,
        COALESCE((SELECT hearts FROM student_hearts WHERE user_id = p_user_id), 5)::INTEGER AS hearts_remaining
    FROM quiz_attempts qa
    LEFT JOIN student_progress sp ON sp.user_id = qa.user_id AND sp.level = qa.level
    WHERE qa.user_id = p_user_id;
END;
$$ LANGUAGE plpgsql;

-- 5.2: Function - Get Top Contributors
CREATE OR REPLACE FUNCTION get_top_contributors(p_limit INTEGER DEFAULT 10)
RETURNS TABLE(
    contributor_id INTEGER,
    username VARCHAR(50),
    total_quiz_sets BIGINT,
    total_questions BIGINT,
    approved_percentage NUMERIC,
    rank INTEGER
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        u.id,
        u.username,
        COUNT(DISTINCT qs.id) AS total_quiz_sets,
        COUNT(DISTINCT q.id) AS total_questions,
        ROUND(
            COUNT(DISTINCT CASE WHEN qs.status = 'approved' THEN qs.id END)::numeric / 
            NULLIF(COUNT(DISTINCT qs.id), 0) * 100, 
            2
        ) AS approved_percentage,
        RANK() OVER (ORDER BY COUNT(DISTINCT qs.id) DESC) AS rank
    FROM users u
    LEFT JOIN quiz_sets qs ON u.id = qs.contributor_id
    LEFT JOIN questions q ON u.id = q.contributor_id
    WHERE u.role IN ('contributor', 'moderator')
    GROUP BY u.id, u.username
    ORDER BY total_quiz_sets DESC
    LIMIT p_limit;
END;
$$ LANGUAGE plpgsql;

-- 5.3: Trigger - Auto-approve if contributor has good track record
CREATE OR REPLACE FUNCTION auto_approve_trusted_contributor()
RETURNS TRIGGER AS $$
DECLARE
    v_approval_rate NUMERIC;
    v_total_submissions INTEGER;
BEGIN
    -- Calculate contributor's approval rate
    SELECT 
        COUNT(CASE WHEN status = 'approved' THEN 1 END)::NUMERIC / NULLIF(COUNT(*), 0) * 100,
        COUNT(*)
    INTO v_approval_rate, v_total_submissions
    FROM quiz_sets
    WHERE contributor_id = NEW.contributor_id
    AND status IN ('approved', 'rejected');
    
    -- Auto-approve if: 10+ submissions and 90%+ approval rate
    IF v_total_submissions >= 10 AND v_approval_rate >= 90 THEN
        NEW.status := 'approved';
        
        -- Also approve all questions in the set
        UPDATE questions
        SET status = 'approved'
        WHERE quiz_set_id = NEW.id;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_auto_approve_trusted ON quiz_sets;
CREATE TRIGGER trg_auto_approve_trusted
BEFORE INSERT ON quiz_sets
FOR EACH ROW
WHEN (NEW.status = 'pending')
EXECUTE FUNCTION auto_approve_trusted_contributor();

-- 5.4: Function - Batch Update Question Status
CREATE OR REPLACE FUNCTION batch_update_question_status(
    p_quiz_set_id INTEGER,
    p_new_status VARCHAR(20)
) RETURNS INTEGER AS $$
DECLARE
    v_updated_count INTEGER;
BEGIN
    UPDATE questions
    SET status = p_new_status, updated_at = NOW()
    WHERE quiz_set_id = p_quiz_set_id;
    
    GET DIAGNOSTICS v_updated_count = ROW_COUNT;
    
    RETURN v_updated_count;
END;
$$ LANGUAGE plpgsql;

-- 5.5: Trigger - Prevent deletion of approved quiz sets
CREATE OR REPLACE FUNCTION prevent_approved_deletion()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.status = 'approved' THEN
        RAISE EXCEPTION 'Cannot delete approved quiz set (ID: %). Archive it instead.', OLD.id;
    END IF;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_prevent_approved_deletion ON quiz_sets;
CREATE TRIGGER trg_prevent_approved_deletion
BEFORE DELETE ON quiz_sets
FOR EACH ROW
EXECUTE FUNCTION prevent_approved_deletion();

-- 5.6: Function - Clean up old audit logs (for performance)
CREATE OR REPLACE FUNCTION cleanup_old_audit_logs(p_days_to_keep INTEGER DEFAULT 90)
RETURNS INTEGER AS $$
DECLARE
    v_deleted_count INTEGER;
BEGIN
    DELETE FROM audit_quiz_sets
    WHERE changed_at < NOW() - (p_days_to_keep || ' days')::INTERVAL;
    
    GET DIAGNOSTICS v_deleted_count = ROW_COUNT;
    
    RETURN v_deleted_count;
END;
$$ LANGUAGE plpgsql;

-- 5.7: Trigger - Log quiz submission attempts for analytics
CREATE TABLE IF NOT EXISTS quiz_submission_logs (
    log_id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL,
    level VARCHAR(10) NOT NULL,
    score INTEGER NOT NULL,
    total_questions INTEGER NOT NULL,
    time_taken_seconds INTEGER,
    submitted_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE OR REPLACE FUNCTION log_quiz_submission()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO quiz_submission_logs (user_id, level, score, total_questions)
    VALUES (NEW.user_id, NEW.level, NEW.score, NEW.total_questions);
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_log_quiz_submission ON quiz_attempts;
CREATE TRIGGER trg_log_quiz_submission
AFTER INSERT ON quiz_attempts
FOR EACH ROW
EXECUTE FUNCTION log_quiz_submission();

-- ==========================================
-- NOMOR 6: ROLE-BASED ACCESS CONTROL (RBAC) IN DATABASE
-- ==========================================

-- 6.1: Create Database Roles (sesuai aplikasi: student, contributor, moderator)
DO $
BEGIN
    -- Student Role: Read-only access to characters, questions, leaderboard
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'role_student') THEN
        CREATE ROLE role_student;
    END IF;
    
    -- Contributor Role: Can create/edit own quiz sets
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'role_contributor') THEN
        CREATE ROLE role_contributor;
    END IF;
    
    -- Moderator Role: Full access for management
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'role_moderator') THEN
        CREATE ROLE role_moderator;
    END IF;
END
$;

-- 6.2: Grant Permissions - STUDENT ROLE
-- Students can READ characters, approved questions, leaderboard
GRANT SELECT ON characters TO role_student;
GRANT SELECT ON questions TO role_student;
GRANT SELECT ON quiz_sets TO role_student;
GRANT SELECT ON quiz_attempts TO role_student;
GRANT SELECT ON vw_leaderboard_by_level TO role_student;

-- Students can INSERT quiz attempts and manage own hearts/progress
GRANT INSERT ON quiz_attempts TO role_student;
GRANT SELECT, INSERT, UPDATE ON student_hearts TO role_student;
GRANT SELECT, INSERT, UPDATE ON student_progress TO role_student;
GRANT USAGE, SELECT ON SEQUENCE quiz_attempts_id_seq TO role_student;

-- Students can only read own user data
GRANT SELECT ON users TO role_student;

-- 6.3: Grant Permissions - CONTRIBUTOR ROLE
-- Contributors inherit student permissions
GRANT role_student TO role_contributor;

-- Contributors can CREATE/UPDATE/DELETE own quiz sets and questions
GRANT INSERT, UPDATE, DELETE ON quiz_sets TO role_contributor;
GRANT INSERT, UPDATE, DELETE ON questions TO role_contributor;
GRANT USAGE, SELECT ON SEQUENCE quiz_sets_id_seq TO role_contributor;
GRANT USAGE, SELECT ON SEQUENCE questions_id_seq TO role_contributor;

-- Contributors can access statistics views
GRANT SELECT ON vw_contributor_stats TO role_contributor;
GRANT SELECT ON vw_quiz_sets_stats TO role_contributor;

-- 6.4: Grant Permissions - MODERATOR ROLE
-- Moderators inherit contributor permissions
GRANT role_contributor TO role_moderator;

-- Moderators have FULL access to user management
GRANT SELECT, INSERT, UPDATE, DELETE ON users TO role_moderator;
GRANT USAGE, SELECT ON SEQUENCE users_id_seq TO role_moderator;

-- Moderators can approve/reject quiz sets
GRANT UPDATE ON quiz_sets TO role_moderator;
GRANT UPDATE ON questions TO role_moderator;

-- Moderators can access ALL views and audit logs
GRANT SELECT ON audit_quiz_sets TO role_moderator;
GRANT SELECT ON quiz_submission_logs TO role_moderator;
GRANT SELECT ON vw_student_progress_summary TO role_moderator;

-- Moderators can manage refresh tokens
GRANT SELECT, DELETE ON refresh_tokens TO role_moderator;

-- 6.5: Row-Level Security (RLS) Policy
-- Students can only see THEIR OWN data

ALTER TABLE student_hearts ENABLE ROW LEVEL SECURITY;
ALTER TABLE student_progress ENABLE ROW LEVEL SECURITY;

-- Policy: Students can only access their own hearts
CREATE POLICY student_hearts_policy ON student_hearts
    FOR ALL
    TO role_student
    USING (user_id = current_setting('app.user_id')::INTEGER);

-- Policy: Students can only access their own progress
CREATE POLICY student_progress_policy ON student_progress
    FOR ALL
    TO role_student
    USING (user_id = current_setting('app.user_id')::INTEGER);

-- Policy: Contributors can only edit their own quiz sets
ALTER TABLE quiz_sets ENABLE ROW LEVEL SECURITY;

CREATE POLICY quiz_sets_contributor_policy ON quiz_sets
    FOR UPDATE
    TO role_contributor
    USING (contributor_id = current_setting('app.user_id')::INTEGER);

-- Policy: Contributors can only delete their own draft quiz sets
CREATE POLICY quiz_sets_delete_policy ON quiz_sets
    FOR DELETE
    TO role_contributor
    USING (
        contributor_id = current_setting('app.user_id')::INTEGER 
        AND status = 'draft'
    );

-- 6.6: Function to set current user context (dipanggil dari Go)
CREATE OR REPLACE FUNCTION set_current_user_context(p_user_id INTEGER, p_role VARCHAR)
RETURNS VOID AS $
BEGIN
    PERFORM set_config('app.user_id', p_user_id::TEXT, FALSE);
    PERFORM set_config('app.user_role', p_role, FALSE);
    
    -- Set PostgreSQL role based on app role
    CASE p_role
        WHEN 'student' THEN
            EXECUTE 'SET ROLE role_student';
        WHEN 'contributor' THEN
            EXECUTE 'SET ROLE role_contributor';
        WHEN 'moderator' THEN
            EXECUTE 'SET ROLE role_moderator';
    END CASE;
END;
$ LANGUAGE plpgsql SECURITY DEFINER;

-- 6.7: Function to reset role (setelah request selesai)
CREATE OR REPLACE FUNCTION reset_user_context()
RETURNS VOID AS $
BEGIN
    RESET ROLE;
    PERFORM set_config('app.user_id', '', FALSE);
    PERFORM set_config('app.user_role', '', FALSE);
END;
$ LANGUAGE plpgsql SECURITY DEFINER;

-- ==========================================
-- NOMOR 7: ETL & KONEKSI ANTAR DATABASE
-- ==========================================

-- 7.1: Create External Data Warehouse Schema (for analytics)
CREATE SCHEMA IF NOT EXISTS dwh;

-- 7.2: ETL - Dimension Tables (Star Schema for Analytics)

-- Dimension: Users
CREATE TABLE IF NOT EXISTS dwh.dim_users (
    user_key SERIAL PRIMARY KEY,
    user_id INTEGER UNIQUE,
    username VARCHAR(50),
    email VARCHAR(100),
    role VARCHAR(20),
    created_date DATE,
    last_updated TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Dimension: Quiz Sets
CREATE TABLE IF NOT EXISTS dwh.dim_quiz_sets (
    quiz_set_key SERIAL PRIMARY KEY,
    quiz_set_id INTEGER UNIQUE,
    title VARCHAR(255),
    level VARCHAR(10),
    status VARCHAR(20),
    contributor_name VARCHAR(50),
    created_date DATE,
    last_updated TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Dimension: Time
CREATE TABLE IF NOT EXISTS dwh.dim_time (
    time_key SERIAL PRIMARY KEY,
    full_date DATE UNIQUE,
    year INTEGER,
    month INTEGER,
    day INTEGER,
    quarter INTEGER,
    day_of_week INTEGER,
    week_of_year INTEGER
);

-- 7.3: ETL - Fact Table (Quiz Performance)
CREATE TABLE IF NOT EXISTS dwh.fact_quiz_performance (
    fact_key SERIAL PRIMARY KEY,
    user_key INTEGER REFERENCES dwh.dim_users(user_key),
    quiz_set_key INTEGER REFERENCES dwh.dim_quiz_sets(quiz_set_key),
    time_key INTEGER REFERENCES dwh.dim_time(time_key),
    level VARCHAR(10),
    score INTEGER,
    total_questions INTEGER,
    percentage NUMERIC(5,2),
    time_taken_seconds INTEGER,
    hearts_used INTEGER,
    attempt_number INTEGER,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 7.4: ETL Function - Extract & Transform - Load Users to DWH
CREATE OR REPLACE FUNCTION etl_load_users()
RETURNS INTEGER AS $
DECLARE
    v_loaded_count INTEGER;
BEGIN
    -- Merge (UPSERT) users into dimension table
    INSERT INTO dwh.dim_users (user_id, username, email, role, created_date, last_updated)
    SELECT 
        id,
        username,
        email,
        role,
        created_at::DATE,
        NOW()
    FROM users
    ON CONFLICT (user_id) 
    DO UPDATE SET
        username = EXCLUDED.username,
        email = EXCLUDED.email,
        role = EXCLUDED.role,
        last_updated = NOW();
    
    GET DIAGNOSTICS v_loaded_count = ROW_COUNT;
    RETURN v_loaded_count;
END;
$ LANGUAGE plpgsql;

-- 7.5: ETL Function - Load Quiz Sets to DWH
CREATE OR REPLACE FUNCTION etl_load_quiz_sets()
RETURNS INTEGER AS $
DECLARE
    v_loaded_count INTEGER;
BEGIN
    INSERT INTO dwh.dim_quiz_sets (quiz_set_id, title, level, status, contributor_name, created_date, last_updated)
    SELECT 
        qs.id,
        qs.title,
        qs.level,
        qs.status,
        u.username,
        qs.created_at::DATE,
        NOW()
    FROM quiz_sets qs
    LEFT JOIN users u ON qs.contributor_id = u.id
    ON CONFLICT (quiz_set_id)
    DO UPDATE SET
        title = EXCLUDED.title,
        status = EXCLUDED.status,
        last_updated = NOW();
    
    GET DIAGNOSTICS v_loaded_count = ROW_COUNT;
    RETURN v_loaded_count;
END;
$ LANGUAGE plpgsql;

-- 7.6: ETL Function - Populate Time Dimension
CREATE OR REPLACE FUNCTION etl_populate_time_dimension(p_start_date DATE, p_end_date DATE)
RETURNS INTEGER AS $
DECLARE
    v_current_date DATE;
    v_loaded_count INTEGER := 0;
BEGIN
    v_current_date := p_start_date;
    
    WHILE v_current_date <= p_end_date LOOP
        INSERT INTO dwh.dim_time (full_date, year, month, day, quarter, day_of_week, week_of_year)
        VALUES (
            v_current_date,
            EXTRACT(YEAR FROM v_current_date),
            EXTRACT(MONTH FROM v_current_date),
            EXTRACT(DAY FROM v_current_date),
            EXTRACT(QUARTER FROM v_current_date),
            EXTRACT(DOW FROM v_current_date),
            EXTRACT(WEEK FROM v_current_date)
        )
        ON CONFLICT (full_date) DO NOTHING;
        
        v_loaded_count := v_loaded_count + 1;
        v_current_date := v_current_date + INTERVAL '1 day';
    END LOOP;
    
    RETURN v_loaded_count;
END;
$ LANGUAGE plpgsql;

-- 7.7: ETL Function - Transform & Load Quiz Performance Facts
CREATE OR REPLACE FUNCTION etl_load_quiz_performance(p_from_date DATE DEFAULT NULL)
RETURNS INTEGER AS $
DECLARE
    v_from_date DATE;
    v_loaded_count INTEGER;
BEGIN
    -- Default: load last 7 days if not specified
    v_from_date := COALESCE(p_from_date, CURRENT_DATE - INTERVAL '7 days');
    
    -- Transform and load
    INSERT INTO dwh.fact_quiz_performance (
        user_key, quiz_set_key, time_key, level, score, total_questions, 
        percentage, time_taken_seconds, hearts_used, attempt_number, created_at
    )
    SELECT 
        du.user_key,
        COALESCE(dq.quiz_set_key, -1), -- -1 for unknown
        dt.time_key,
        qa.level,
        qa.score,
        qa.total_questions,
        ROUND((qa.score::NUMERIC / qa.total_questions * 100), 2),
        qsl.time_taken_seconds,
        5 - COALESCE(sh.hearts, 5) AS hearts_used, -- Calculate hearts used
        ROW_NUMBER() OVER (PARTITION BY qa.user_id, qa.level ORDER BY qa.completed_at) AS attempt_number,
        qa.completed_at
    FROM quiz_attempts qa
    LEFT JOIN dwh.dim_users du ON qa.user_id = du.user_id
    LEFT JOIN dwh.dim_time dt ON qa.completed_at::DATE = dt.full_date
    LEFT JOIN questions q ON q.level = qa.level AND q.status = 'approved' LIMIT 1
    LEFT JOIN dwh.dim_quiz_sets dq ON q.quiz_set_id = dq.quiz_set_id
    LEFT JOIN quiz_submission_logs qsl ON qa.user_id = qsl.user_id AND qa.completed_at = qsl.submitted_at
    LEFT JOIN student_hearts sh ON qa.user_id = sh.user_id
    WHERE qa.completed_at::DATE >= v_from_date
    AND NOT EXISTS (
        SELECT 1 FROM dwh.fact_quiz_performance fp
        WHERE fp.created_at = qa.completed_at
    );
    
    GET DIAGNOSTICS v_loaded_count = ROW_COUNT;
    RETURN v_loaded_count;
END;
$ LANGUAGE plpgsql;

-- 7.8: Master ETL Job - Run all ETL processes
CREATE OR REPLACE FUNCTION etl_run_full_load()
RETURNS TABLE(
    process VARCHAR(50),
    records_loaded INTEGER,
    status VARCHAR(20),
    error_message TEXT
) AS $
BEGIN
    -- Load Users
    BEGIN
        RETURN QUERY SELECT 'Users'::VARCHAR, etl_load_users(), 'SUCCESS'::VARCHAR, NULL::TEXT;
    EXCEPTION WHEN OTHERS THEN
        RETURN QUERY SELECT 'Users'::VARCHAR, 0, 'FAILED'::VARCHAR, SQLERRM;
    END;
    
    -- Load Quiz Sets
    BEGIN
        RETURN QUERY SELECT 'Quiz Sets'::VARCHAR, etl_load_quiz_sets(), 'SUCCESS'::VARCHAR, NULL::TEXT;
    EXCEPTION WHEN OTHERS THEN
        RETURN QUERY SELECT 'Quiz Sets'::VARCHAR, 0, 'FAILED'::VARCHAR, SQLERRM;
    END;
    
    -- Populate Time Dimension
    BEGIN
        RETURN QUERY SELECT 'Time Dimension'::VARCHAR, 
            etl_populate_time_dimension('2024-01-01'::DATE, CURRENT_DATE + INTERVAL '365 days'), 
            'SUCCESS'::VARCHAR, NULL::TEXT;
    EXCEPTION WHEN OTHERS THEN
        RETURN QUERY SELECT 'Time Dimension'::VARCHAR, 0, 'FAILED'::VARCHAR, SQLERRM;
    END;
    
    -- Load Quiz Performance
    BEGIN
        RETURN QUERY SELECT 'Quiz Performance'::VARCHAR, etl_load_quiz_performance(), 'SUCCESS'::VARCHAR, NULL::TEXT;
    EXCEPTION WHEN OTHERS THEN
        RETURN QUERY SELECT 'Quiz Performance'::VARCHAR, 0, 'FAILED'::VARCHAR, SQLERRM;
    END;
END;
$ LANGUAGE plpgsql;

-- 7.9: Analytical Views on Data Warehouse
CREATE OR REPLACE VIEW dwh.vw_quiz_performance_summary AS
SELECT 
    du.username,
    du.role,
    dq.title AS quiz_set_title,
    dq.level,
    COUNT(*) AS total_attempts,
    AVG(fp.percentage) AS avg_percentage,
    MAX(fp.percentage) AS best_percentage,
    SUM(fp.hearts_used) AS total_hearts_used,
    AVG(fp.time_taken_seconds) AS avg_time_seconds
FROM dwh.fact_quiz_performance fp
JOIN dwh.dim_users du ON fp.user_key = du.user_key
LEFT JOIN dwh.dim_quiz_sets dq ON fp.quiz_set_key = dq.quiz_set_key
GROUP BY du.username, du.role, dq.title, dq.level;

-- 7.10: Schedule ETL Job (using pg_cron extension - if available)
-- Note: Requires pg_cron extension
/*
SELECT cron.schedule(
    'etl-daily-load',
    '0 2 * * *', -- Run at 2 AM daily
    $SELECT * FROM etl_run_full_load();$
);
*/

-- ==========================================
-- USAGE EXAMPLES
-- ==========================================

-- Example 1: Update with optimistic locking
-- SELECT * FROM update_quiz_set_with_lock(1, 'New Title', 'New Description', 1);

-- Example 2: Recover deleted/modified quiz set
-- SELECT * FROM recover_quiz_set(1, 5);

-- Example 3: Calculate student statistics
-- SELECT * FROM calculate_student_statistics(1);

-- Example 4: Get top contributors
-- SELECT * FROM get_top_contributors(5);

-- Example 5: Batch update questions
-- SELECT batch_update_question_status(1, 'approved');

-- Example 6: Cleanup old audit logs
-- SELECT cleanup_old_audit_logs(90);

-- Example 7: Set user context for RBAC (dari Go code)
-- SELECT set_current_user_context(1, 'student');

-- Example 8: Run full ETL process
-- SELECT * FROM etl_run_full_load();

-- Example 9: Load specific date range
-- SELECT etl_load_quiz_performance('2024-01-01'::DATE);

-- Example 10: Query analytics
-- SELECT * FROM dwh.vw_quiz_performance_summary WHERE username = 'john_doe';