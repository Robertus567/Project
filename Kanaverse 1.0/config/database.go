package config

import (
	"database/sql"
	"log"
	"os"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

var DB *sql.DB

func InitDB() {
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️  No .env file found, using environment variables")
	}

	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		log.Fatal("❌ DATABASE_URL environment variable is required!")
	}

	var err error
	DB, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	if err = DB.Ping(); err != nil {
		createDatabase()
		DB, err = sql.Open("postgres", connStr)
		if err != nil {
			log.Fatal("Failed to connect after creating database:", err)
		}
	}

	createTables()
	createViews()       // NEW: Nomor 1 - Views untuk query kompleks
	createIndexes()     // NEW: Nomor 2 - Indexing untuk optimasi
	createConstraints() // NEW: Nomor 1 - Constraints untuk integritas
	seedData()
	log.Println("✅ Database initialized successfully with advanced features")
}

func createDatabase() {
	host := os.Getenv("DB_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("DB_PORT")
	if port == "" {
		port = "5432"
	}
	user := os.Getenv("DB_USER")
	if user == "" {
		user = "postgres"
	}
	password := os.Getenv("DB_PASSWORD")
	if password == "" {
		log.Fatal("❌ DB_PASSWORD environment variable is required for database creation!")
	}
	dbName := os.Getenv("DB_NAME")
	if dbName == "" {
		dbName = "hiragana_katakana_app"
	}

	connStr := "host=" + host + " port=" + port + " user=" + user + " password=" + password + " sslmode=disable"

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal("Failed to connect to postgres:", err)
	}
	defer db.Close()

	_, err = db.Exec("CREATE DATABASE " + dbName)
	if err != nil {
		log.Println("Database might already exist:", err)
	}
}

func createTables() {
	queries := []string{
		// ==========================================
		// NOMOR 1: Struktur Database dengan Normalisasi
		// ==========================================

		// Tabel USERS - 3NF Normalized
		`CREATE TABLE IF NOT EXISTS users (
			id SERIAL PRIMARY KEY,
			username VARCHAR(50) UNIQUE NOT NULL,
			email VARCHAR(100) UNIQUE NOT NULL,
			password VARCHAR(255) NOT NULL,
			role VARCHAR(20) NOT NULL CHECK (role IN ('student', 'contributor', 'moderator')),
			avatar_url VARCHAR(255),
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Constraint untuk integritas data
			CONSTRAINT email_format CHECK (email ~* '^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Z|a-z]{2,}$'),
			CONSTRAINT username_length CHECK (LENGTH(username) >= 3)
		)`,

		// Tabel REFRESH_TOKENS dengan ON DELETE CASCADE
		`CREATE TABLE IF NOT EXISTS refresh_tokens (
			id SERIAL PRIMARY KEY,
			user_id INTEGER NOT NULL,
			token VARCHAR(500) UNIQUE NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Foreign Key dengan CASCADE untuk integritas referensial
			CONSTRAINT fk_refresh_user FOREIGN KEY (user_id) 
				REFERENCES users(id) ON DELETE CASCADE,
			-- NOMOR 1: Check constraint untuk validasi
			CONSTRAINT valid_expiry CHECK (expires_at > created_at)
		)`,

		// Tabel CHARACTERS - Master data
		`CREATE TABLE IF NOT EXISTS characters (
			id SERIAL PRIMARY KEY,
			character VARCHAR(10) NOT NULL,
			romaji VARCHAR(10) NOT NULL,
			type VARCHAR(10) NOT NULL CHECK (type IN ('hiragana', 'katakana')),
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Unique constraint untuk kombinasi
			CONSTRAINT unique_char_type UNIQUE (character, type)
		)`,

		// Tabel QUIZ_SETS dengan relasi kompleks
		`CREATE TABLE IF NOT EXISTS quiz_sets (
			id SERIAL PRIMARY KEY,
			title VARCHAR(255) NOT NULL,
			description TEXT,
			level VARCHAR(10) NOT NULL CHECK (level IN ('1', '2', '3', '4', '5', '6', '7', '8', '9', '10')),
			time_limit_minutes INTEGER DEFAULT 10 CHECK (time_limit_minutes > 0),
			status VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'pending', 'approved', 'rejected')),
			contributor_id INTEGER,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Foreign Key dengan SET NULL untuk soft delete
			CONSTRAINT fk_quizset_contributor FOREIGN KEY (contributor_id) 
				REFERENCES users(id) ON DELETE SET NULL,
			-- NOMOR 1: Check constraint untuk validasi bisnis logic
			CONSTRAINT valid_time_limit CHECK (time_limit_minutes BETWEEN 1 AND 120)
		)`,

		// Tabel QUESTIONS dengan normalisasi penuh
		`CREATE TABLE IF NOT EXISTS questions (
			id SERIAL PRIMARY KEY,
			quiz_set_id INTEGER,
			character_id INTEGER NOT NULL,
			character_ids TEXT,
			question_text TEXT NOT NULL,
			correct_answer VARCHAR(50) NOT NULL,
			option_a VARCHAR(50) NOT NULL,
			option_b VARCHAR(50) NOT NULL,
			option_c VARCHAR(50) NOT NULL,
			option_d VARCHAR(50) NOT NULL,
			image_url VARCHAR(255),
			level VARCHAR(10) NOT NULL CHECK (level IN ('1', '2', '3', '4', '5', '6', '7', '8', '9', '10')),
			status VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'pending', 'approved', 'rejected')),
			contributor_id INTEGER,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Multiple Foreign Keys dengan CASCADE
			CONSTRAINT fk_question_quizset FOREIGN KEY (quiz_set_id) 
				REFERENCES quiz_sets(id) ON DELETE CASCADE,
			CONSTRAINT fk_question_character FOREIGN KEY (character_id) 
				REFERENCES characters(id) ON DELETE CASCADE,
			CONSTRAINT fk_question_contributor FOREIGN KEY (contributor_id) 
				REFERENCES users(id) ON DELETE SET NULL,
			-- NOMOR 1: Check constraint untuk opsi jawaban
			CONSTRAINT valid_correct_answer CHECK (correct_answer IN (option_a, option_b, option_c, option_d)),
			CONSTRAINT question_not_empty CHECK (LENGTH(TRIM(question_text)) > 0)
		)`,

		// Tabel QUIZ_ATTEMPTS dengan tracking detail
		`CREATE TABLE IF NOT EXISTS quiz_attempts (
			id SERIAL PRIMARY KEY,
			user_id INTEGER NOT NULL,
			level VARCHAR(10) NOT NULL CHECK (level IN ('1', '2', '3', '4', '5', '6', '7', '8', '9', '10')),
			score INTEGER NOT NULL CHECK (score >= 0),
			total_questions INTEGER NOT NULL CHECK (total_questions > 0),
			completed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Foreign Key dengan CASCADE
			CONSTRAINT fk_attempt_user FOREIGN KEY (user_id) 
				REFERENCES users(id) ON DELETE CASCADE,
			-- NOMOR 1: Check constraint untuk validasi skor
			CONSTRAINT valid_score CHECK (score <= total_questions)
		)`,

		// Tabel LOGIN_ATTEMPTS untuk security tracking
		`CREATE TABLE IF NOT EXISTS login_attempts (
			id SERIAL PRIMARY KEY,
			username VARCHAR(50) NOT NULL,
			ip_address VARCHAR(45),
			success BOOLEAN NOT NULL,
			attempted_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Index akan dibuat di createIndexes()
			CONSTRAINT valid_ip CHECK (ip_address IS NULL OR LENGTH(ip_address) >= 7)
		)`,

		// Tabel STUDENT_HEARTS dengan business logic
		`CREATE TABLE IF NOT EXISTS student_hearts (
			user_id INTEGER PRIMARY KEY,
			hearts INTEGER NOT NULL DEFAULT 5 CHECK (hearts >= 0 AND hearts <= 5),
			last_reset TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Foreign Key dengan CASCADE
			CONSTRAINT fk_hearts_user FOREIGN KEY (user_id) 
				REFERENCES users(id) ON DELETE CASCADE
		)`,

		// Tabel STUDENT_PROGRESS dengan tracking detail
		`CREATE TABLE IF NOT EXISTS student_progress (
			id SERIAL PRIMARY KEY,
			user_id INTEGER NOT NULL,
			level VARCHAR(10) NOT NULL CHECK (level IN ('1', '2', '3', '4', '5', '6', '7', '8', '9', '10')),
			best_score INTEGER NOT NULL DEFAULT 0 CHECK (best_score >= 0),
			total_questions INTEGER NOT NULL DEFAULT 0 CHECK (total_questions >= 0),
			percentage DECIMAL(5,2) NOT NULL DEFAULT 0 CHECK (percentage >= 0 AND percentage <= 100),
			completed BOOLEAN NOT NULL DEFAULT FALSE,
			completed_at TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			-- NOMOR 1: Unique constraint untuk kombinasi user-level
			CONSTRAINT unique_user_level UNIQUE(user_id, level),
			-- NOMOR 1: Foreign Key dengan CASCADE
			CONSTRAINT fk_progress_user FOREIGN KEY (user_id) 
				REFERENCES users(id) ON DELETE CASCADE,
			-- NOMOR 1: Check constraint untuk business logic
			CONSTRAINT valid_completion CHECK (
				(completed = TRUE AND percentage >= 60) OR 
				(completed = FALSE)
			),
			CONSTRAINT valid_score_relation CHECK (best_score <= total_questions OR total_questions = 0)
		)`,
	}

	for _, query := range queries {
		if _, err := DB.Exec(query); err != nil {
			log.Printf("Error creating table: %v\n", err)
		}
	}

	// Add columns if not exist (for existing databases)
	DB.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar_url VARCHAR(255)`)
	DB.Exec(`ALTER TABLE questions ADD COLUMN IF NOT EXISTS character_ids TEXT`)
	DB.Exec(`ALTER TABLE questions ADD COLUMN IF NOT EXISTS image_url VARCHAR(255)`)

	log.Println("✅ Tables created with normalization and constraints")
}

// ==========================================
// NOMOR 2: INDEXING untuk Optimasi Query
// ==========================================
func createIndexes() {
	indexes := []string{
		// Indexes untuk USERS
		`CREATE INDEX IF NOT EXISTS idx_users_role ON users(role)`,
		`CREATE INDEX IF NOT EXISTS idx_users_email ON users(email)`,
		`CREATE INDEX IF NOT EXISTS idx_users_username ON users(username)`,

		// Indexes untuk QUIZ_SETS dengan composite index
		`CREATE INDEX IF NOT EXISTS idx_quiz_sets_status ON quiz_sets(status)`,
		`CREATE INDEX IF NOT EXISTS idx_quiz_sets_level ON quiz_sets(level)`,
		`CREATE INDEX IF NOT EXISTS idx_quiz_sets_contributor ON quiz_sets(contributor_id)`,
		// NOMOR 2: Composite index untuk query umum
		`CREATE INDEX IF NOT EXISTS idx_quiz_sets_status_level ON quiz_sets(status, level)`,

		// Indexes untuk QUESTIONS dengan composite
		`CREATE INDEX IF NOT EXISTS idx_questions_quiz_set ON questions(quiz_set_id)`,
		`CREATE INDEX IF NOT EXISTS idx_questions_status ON questions(status)`,
		`CREATE INDEX IF NOT EXISTS idx_questions_level ON questions(level)`,
		`CREATE INDEX IF NOT EXISTS idx_questions_character ON questions(character_id)`,
		// NOMOR 2: Composite index untuk filtering umum
		`CREATE INDEX IF NOT EXISTS idx_questions_status_level ON questions(status, level)`,
		`CREATE INDEX IF NOT EXISTS idx_questions_contributor_status ON questions(contributor_id, status)`,

		// Indexes untuk QUIZ_ATTEMPTS dengan composite untuk leaderboard
		`CREATE INDEX IF NOT EXISTS idx_quiz_attempts_user ON quiz_attempts(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_quiz_attempts_level ON quiz_attempts(level)`,
		// NOMOR 2: Composite index untuk leaderboard query
		`CREATE INDEX IF NOT EXISTS idx_quiz_attempts_level_score ON quiz_attempts(level, score DESC, completed_at ASC)`,
		`CREATE INDEX IF NOT EXISTS idx_quiz_attempts_user_level ON quiz_attempts(user_id, level)`,

		// Indexes untuk REFRESH_TOKENS
		`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user ON refresh_tokens(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_token ON refresh_tokens(token)`,
		`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_expires ON refresh_tokens(expires_at)`,

		// Indexes untuk LOGIN_ATTEMPTS
		`CREATE INDEX IF NOT EXISTS idx_login_attempts_username ON login_attempts(username)`,
		// NOMOR 2: Partial index untuk failed attempts (lebih efisien)
		`CREATE INDEX IF NOT EXISTS idx_login_attempts_failed ON login_attempts(username, attempted_at) WHERE success = FALSE`,

		// Indexes untuk STUDENT_PROGRESS
		`CREATE INDEX IF NOT EXISTS idx_student_progress_user_level ON student_progress(user_id, level)`,
		`CREATE INDEX IF NOT EXISTS idx_student_progress_completed ON student_progress(completed, level)`,

		// Indexes untuk CHARACTERS
		`CREATE INDEX IF NOT EXISTS idx_characters_type ON characters(type)`,
		`CREATE INDEX IF NOT EXISTS idx_characters_romaji ON characters(romaji)`,
	}

	for _, idx := range indexes {
		if _, err := DB.Exec(idx); err != nil {
			log.Printf("Error creating index: %v\n", err)
		}
	}

	log.Println("✅ Indexes created for query optimization")
}

// ==========================================
// NOMOR 1: VIEWS untuk Query Kompleks
// ==========================================
func createViews() {
	views := []string{
		// View untuk Leaderboard Per Level (menyederhanakan query kompleks)
		`CREATE OR REPLACE VIEW vw_leaderboard_by_level AS
		WITH ranked_attempts AS (
			SELECT 
				u.id as user_id,
				u.username,
				qa.level,
				qa.score,
				qa.total_questions,
				ROUND((qa.score::numeric / qa.total_questions::numeric * 100), 2) as accuracy,
				qa.completed_at,
				ROW_NUMBER() OVER (
					PARTITION BY qa.level, u.id 
					ORDER BY qa.score DESC, qa.completed_at ASC
				) as rn
			FROM users u
			JOIN quiz_attempts qa ON u.id = qa.user_id
		)
		SELECT 
			username,
			level,
			score,
			total_questions,
			accuracy,
			completed_at
		FROM ranked_attempts
		WHERE rn = 1
		ORDER BY level, score DESC, completed_at ASC`,

		// View untuk Quiz Sets dengan Statistics
		`CREATE OR REPLACE VIEW vw_quiz_sets_stats AS
		SELECT 
			qs.id,
			qs.title,
			qs.description,
			qs.level,
			qs.time_limit_minutes,
			qs.status,
			qs.contributor_id,
			u.username as contributor_name,
			COUNT(q.id) as question_count,
			COUNT(CASE WHEN q.status = 'approved' THEN 1 END) as approved_questions,
			qs.created_at,
			qs.updated_at
		FROM quiz_sets qs
		LEFT JOIN users u ON qs.contributor_id = u.id
		LEFT JOIN questions q ON qs.id = q.quiz_set_id
		GROUP BY qs.id, qs.title, qs.description, qs.level, qs.time_limit_minutes, 
				 qs.status, qs.contributor_id, u.username, qs.created_at, qs.updated_at`,

		// View untuk Student Progress Summary
		`CREATE OR REPLACE VIEW vw_student_progress_summary AS
		SELECT 
			u.id as user_id,
			u.username,
			u.role,
			sh.hearts,
			sh.last_reset,
			COUNT(sp.level) as levels_attempted,
			COUNT(CASE WHEN sp.completed = TRUE THEN 1 END) as levels_completed,
			COALESCE(AVG(sp.percentage), 0) as avg_percentage,
			MAX(sp.updated_at) as last_activity
		FROM users u
		LEFT JOIN student_hearts sh ON u.id = sh.user_id
		LEFT JOIN student_progress sp ON u.id = sp.user_id
		WHERE u.role = 'student'
		GROUP BY u.id, u.username, u.role, sh.hearts, sh.last_reset`,

		// View untuk Contributor Statistics
		`CREATE OR REPLACE VIEW vw_contributor_stats AS
		SELECT 
			u.id as contributor_id,
			u.username,
			COUNT(DISTINCT qs.id) as total_quiz_sets,
			COUNT(DISTINCT q.id) as total_questions,
			COUNT(CASE WHEN qs.status = 'approved' THEN 1 END) as approved_sets,
			COUNT(CASE WHEN qs.status = 'pending' THEN 1 END) as pending_sets,
			COUNT(CASE WHEN qs.status = 'rejected' THEN 1 END) as rejected_sets
		FROM users u
		LEFT JOIN quiz_sets qs ON u.id = qs.contributor_id
		LEFT JOIN questions q ON u.id = q.contributor_id
		WHERE u.role IN ('contributor', 'moderator')
		GROUP BY u.id, u.username`,
	}

	for _, view := range views {
		if _, err := DB.Exec(view); err != nil {
			log.Printf("Error creating view: %v\n", err)
		}
	}

	log.Println("✅ Views created for complex queries")
}

// ==========================================
// NOMOR 1: Additional Constraints
// ==========================================
func createConstraints() {
	constraints := []string{
		// Pastikan tidak ada duplikasi constraint yang sudah ada di CREATE TABLE
		// Ini hanya untuk constraint tambahan yang mungkin diperlukan

		// Trigger untuk auto-update updated_at
		`CREATE OR REPLACE FUNCTION update_updated_at_column()
		RETURNS TRIGGER AS $$
		BEGIN
			NEW.updated_at = CURRENT_TIMESTAMP;
			RETURN NEW;
		END;
		$$ language 'plpgsql'`,

		`DROP TRIGGER IF EXISTS update_users_updated_at ON users`,
		`CREATE TRIGGER update_users_updated_at BEFORE UPDATE ON users
		FOR EACH ROW EXECUTE FUNCTION update_updated_at_column()`,

		`DROP TRIGGER IF EXISTS update_quiz_sets_updated_at ON quiz_sets`,
		`CREATE TRIGGER update_quiz_sets_updated_at BEFORE UPDATE ON quiz_sets
		FOR EACH ROW EXECUTE FUNCTION update_updated_at_column()`,

		`DROP TRIGGER IF EXISTS update_questions_updated_at ON questions`,
		`CREATE TRIGGER update_questions_updated_at BEFORE UPDATE ON questions
		FOR EACH ROW EXECUTE FUNCTION update_updated_at_column()`,

		`DROP TRIGGER IF EXISTS update_student_progress_updated_at ON student_progress`,
		`CREATE TRIGGER update_student_progress_updated_at BEFORE UPDATE ON student_progress
		FOR EACH ROW EXECUTE FUNCTION update_updated_at_column()`,
	}

	for _, constraint := range constraints {
		if _, err := DB.Exec(constraint); err != nil {
			log.Printf("Note creating constraint/trigger: %v\n", err)
		}
	}

	log.Println("✅ Additional constraints and triggers created")
}

func seedData() {
	var count int
	DB.QueryRow("SELECT COUNT(*) FROM characters").Scan(&count)
	if count > 0 {
		return
	}

	hiragana := []struct {
		char   string
		romaji string
	}{
		{"あ", "a"}, {"い", "i"}, {"う", "u"}, {"え", "e"}, {"お", "o"},
		{"か", "ka"}, {"き", "ki"}, {"く", "ku"}, {"け", "ke"}, {"こ", "ko"},
		{"さ", "sa"}, {"し", "shi"}, {"す", "su"}, {"せ", "se"}, {"そ", "so"},
		{"た", "ta"}, {"ち", "chi"}, {"つ", "tsu"}, {"て", "te"}, {"と", "to"},
		{"な", "na"}, {"に", "ni"}, {"ぬ", "nu"}, {"ね", "ne"}, {"の", "no"},
		{"は", "ha"}, {"ひ", "hi"}, {"ふ", "fu"}, {"へ", "he"}, {"ほ", "ho"},
		{"ま", "ma"}, {"み", "mi"}, {"む", "mu"}, {"め", "me"}, {"も", "mo"},
		{"や", "ya"}, {"ゆ", "yu"}, {"よ", "yo"},
		{"ら", "ra"}, {"り", "ri"}, {"る", "ru"}, {"れ", "re"}, {"ろ", "ro"},
		{"わ", "wa"}, {"を", "wo"}, {"ん", "n"},
		{"が", "ga"}, {"ぎ", "gi"}, {"ぐ", "gu"}, {"げ", "ge"}, {"ご", "go"},
		{"ざ", "za"}, {"じ", "ji"}, {"ず", "zu"}, {"ぜ", "ze"}, {"ぞ", "zo"},
		{"だ", "da"}, {"ぢ", "ji"}, {"づ", "zu"}, {"で", "de"}, {"ど", "do"},
		{"ば", "ba"}, {"び", "bi"}, {"ぶ", "bu"}, {"べ", "be"}, {"ぼ", "bo"},
		{"ぱ", "pa"}, {"ぴ", "pi"}, {"ぷ", "pu"}, {"ぺ", "pe"}, {"ぽ", "po"},
	}

	katakana := []struct {
		char   string
		romaji string
	}{
		{"ア", "a"}, {"イ", "i"}, {"ウ", "u"}, {"エ", "e"}, {"オ", "o"},
		{"カ", "ka"}, {"キ", "ki"}, {"ク", "ku"}, {"ケ", "ke"}, {"コ", "ko"},
		{"サ", "sa"}, {"シ", "shi"}, {"ス", "su"}, {"セ", "se"}, {"ソ", "so"},
		{"タ", "ta"}, {"チ", "chi"}, {"ツ", "tsu"}, {"テ", "te"}, {"ト", "to"},
		{"ナ", "na"}, {"ニ", "ni"}, {"ヌ", "nu"}, {"ネ", "ne"}, {"ノ", "no"},
		{"ハ", "ha"}, {"ヒ", "hi"}, {"フ", "fu"}, {"ヘ", "he"}, {"ホ", "ho"},
		{"マ", "ma"}, {"ミ", "mi"}, {"ム", "mu"}, {"メ", "me"}, {"モ", "mo"},
		{"ヤ", "ya"}, {"ユ", "yu"}, {"ヨ", "yo"},
		{"ラ", "ra"}, {"リ", "ri"}, {"ル", "ru"}, {"レ", "re"}, {"ロ", "ro"},
		{"ワ", "wa"}, {"ヲ", "wo"}, {"ン", "n"},
		{"ガ", "ga"}, {"ギ", "gi"}, {"グ", "gu"}, {"ゲ", "ge"}, {"ゴ", "go"},
		{"ザ", "za"}, {"ジ", "ji"}, {"ズ", "zu"}, {"ゼ", "ze"}, {"ゾ", "zo"},
		{"ダ", "da"}, {"ヂ", "ji"}, {"ヅ", "zu"}, {"デ", "de"}, {"ド", "do"},
		{"バ", "ba"}, {"ビ", "bi"}, {"ブ", "bu"}, {"ベ", "be"}, {"ボ", "bo"},
		{"パ", "pa"}, {"ピ", "pi"}, {"プ", "pu"}, {"ペ", "pe"}, {"ポ", "po"},
	}

	for _, h := range hiragana {
		DB.Exec("INSERT INTO characters (character, romaji, type) VALUES ($1, $2, 'hiragana') ON CONFLICT DO NOTHING", h.char, h.romaji)
	}

	for _, k := range katakana {
		DB.Exec("INSERT INTO characters (character, romaji, type) VALUES ($1, $2, 'katakana') ON CONFLICT DO NOTHING", k.char, k.romaji)
	}

	adminPassword := os.Getenv("ADMIN_DEFAULT_PASSWORD")
	if adminPassword == "" {
		log.Println("⚠️  ADMIN_DEFAULT_PASSWORD not set, using default (NOT RECOMMENDED)")
		adminPassword = "ModeratorSecure2024!"
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	if err != nil {
		log.Println("Error hashing admin password:", err)
		return
	}

	DB.Exec(`INSERT INTO users (username, email, password, role) 
		VALUES ('admin', 'admin@kanaverse.local', $1, 'moderator')
		ON CONFLICT (username) DO NOTHING`, string(hashedPassword))

	log.Println("✅ Database seeded successfully")
	log.Println("==================================================")
	log.Println("DEFAULT MODERATOR CREDENTIALS:")
	log.Println("Username: admin")
	log.Println("Password: " + adminPassword)
	log.Println("==================================================")
	log.Println("⚠️  IMPORTANT: Change default password immediately in production!")
}

func CloseDB() {
	if DB != nil {
		DB.Close()
	}
}
