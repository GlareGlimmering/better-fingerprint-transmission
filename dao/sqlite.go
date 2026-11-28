package dao

import (
	"errors"
	"fmt"
	"github.com/glebarez/sqlite"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
	"h-ui/model/constant"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var sqlInitStr = "CREATE TABLE IF NOT EXISTS account\n(\n    id             INTEGER PRIMARY KEY AUTOINCREMENT,\n    username       TEXT    NOT NULL UNIQUE DEFAULT '',\n    pass           TEXT    NOT NULL        DEFAULT '',\n    con_pass       TEXT    NOT NULL        DEFAULT '',\n    quota          INTEGER NOT NULL        DEFAULT 0,\n    download       INTEGER NOT NULL        DEFAULT 0,\n    upload         INTEGER NOT NULL        DEFAULT 0,\n    expire_time    INTEGER NOT NULL        DEFAULT 0,\n    kick_util_time INTEGER NOT NULL        DEFAULT 0,\n    device_no      INTEGER NOT NULL        DEFAULT 3,\n    role           TEXT    NOT NULL        DEFAULT 'user',\n    deleted        INTEGER NOT NULL        DEFAULT 0,\n    create_time    TIMESTAMP               DEFAULT CURRENT_TIMESTAMP,\n    update_time    TIMESTAMP               DEFAULT CURRENT_TIMESTAMP\n);\nALTER TABLE account\n    ADD COLUMN login_at INTEGER NOT NULL DEFAULT 0;\nALTER TABLE account\n    ADD COLUMN con_at INTEGER NOT NULL DEFAULT 0;\nALTER TABLE account\n    ADD COLUMN remark INTEGER NOT NULL DEFAULT '';\nALTER TABLE account\n    ADD COLUMN outbound TEXT NOT NULL DEFAULT '';\nCREATE INDEX IF NOT EXISTS account_deleted_index ON account (deleted);\nCREATE INDEX IF NOT EXISTS account_username_index ON account (username);\nCREATE INDEX IF NOT EXISTS account_con_pass_index ON account (con_pass);\nCREATE INDEX IF NOT EXISTS account_pass_index ON account (pass);\nCREATE TABLE IF NOT EXISTS config\n(\n    id          INTEGER PRIMARY KEY AUTOINCREMENT,\n    key         TEXT NOT NULL UNIQUE DEFAULT '',\n    value       TEXT NOT NULL        DEFAULT '',\n    remark      TEXT NOT NULL        DEFAULT '',\n    create_time TIMESTAMP            DEFAULT CURRENT_TIMESTAMP,\n    update_time TIMESTAMP            DEFAULT CURRENT_TIMESTAMP\n);\nCREATE INDEX IF NOT EXISTS config_key_index ON config (key);\nINSERT INTO config (key, value, remark)\nSELECT 'H_UI_WEB_PORT', '8081', 'H UI Web Port'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'H_UI_WEB_PORT');\nINSERT INTO config (key, value, remark)\nSELECT 'H_UI_WEB_CONTEXT', '/', 'H UI Web Context'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'H_UI_WEB_CONTEXT');\nINSERT INTO config (key, value, remark)\nSELECT 'H_UI_CRT_PATH', '', 'H UI Crt File Path'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'H_UI_CRT_PATH');\nINSERT INTO config (key, value, remark)\nSELECT 'H_UI_KEY_PATH', '', 'H UI Key File Path'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'H_UI_KEY_PATH');\nINSERT INTO config (key, value, remark)\nSELECT 'JWT_SECRET', hex(randomblob(10)), 'JWT Secret'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'JWT_SECRET');\nINSERT INTO config (key, value, remark)\nSELECT 'HYSTERIA2_ENABLE', '0', 'Hysteria2 Switch'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'HYSTERIA2_ENABLE');\nINSERT INTO config (key, value, remark)\nSELECT 'HYSTERIA2_CONFIG', '', 'Hysteria2 Config'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'HYSTERIA2_CONFIG');\nINSERT INTO config (key, value, remark)\nSELECT 'HYSTERIA2_TRAFFIC_TIME', '1', 'Hysteria2 Traffic Time'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'HYSTERIA2_TRAFFIC_TIME');\nINSERT INTO config (key, value, remark)\nSELECT 'HYSTERIA2_CONFIG_REMARK', '', 'Hysteria2 Config Remark'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'HYSTERIA2_CONFIG_REMARK');\nINSERT INTO config (key, value, remark)\nSELECT 'HYSTERIA2_CONFIG_PORT_HOPPING', '', 'Hysteria2 Config Port Hopping'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'HYSTERIA2_CONFIG_PORT_HOPPING');\nINSERT INTO config (key, value, remark)\nSELECT 'RESET_TRAFFIC_CRON', '', 'Reset Traffic Cron'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'RESET_TRAFFIC_CRON');\nINSERT INTO config (key, value, remark)\nSELECT 'CLASH_EXTENSION', '', 'Clash Subscription Extension'\n    WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = 'CLASH_EXTENSION');"

var sqliteDB *gorm.DB

func InitSqliteDB() error {
	var err error
	databasePath := filepath.Join(os.Getenv("HUI_DATA"), filepath.FromSlash(constant.SqliteDBPath))
	if err = os.MkdirAll(filepath.Dir(databasePath), 0750); err != nil {
		logrus.Errorf("sqlite directory create err: %v", err)
		return errors.New("sqlite directory create err")
	}
	if err = protectSQLiteFiles(databasePath); err != nil {
		return err
	}
	// Each pooled connection must use secure_delete, including those opened
	// after startup. A one-off PRAGMA would only configure one connection.
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(databasePath), RawQuery: "_pragma=secure_delete%28ON%29"}
	if !filepath.IsAbs(databasePath) {
		dsn.Opaque = (&url.URL{Path: filepath.ToSlash(databasePath)}).EscapedPath()
		dsn.Path = ""
	} else if filepath.VolumeName(databasePath) != "" {
		dsn.Path = "/" + dsn.Path
	}
	sqliteDB, err = gorm.Open(sqlite.Open(dsn.String()), &gorm.Config{
		TranslateError: true,
		Logger: logger.New(
			log.New(os.Stdout, "\r\n", log.LstdFlags),
			logger.Config{
				SlowThreshold:             time.Second,
				LogLevel:                  logger.Silent,
				IgnoreRecordNotFoundError: true,
				ParameterizedQueries:      true,
				Colorful:                  false,
			},
		),
		NamingStrategy: schema.NamingStrategy{
			SingularTable: true,
		},
	})
	if err != nil {
		logrus.Errorf("sqlite open err: %v", err)
		return errors.New("sqlite open err")
	}
	return nil
}

func InitSql(port string) error {
	if err := InitSqliteSchema(); err != nil {
		return err
	}
	if port != "" {
		var result string
		db, err := sqliteDB.DB()
		if err != nil {
			return err
		}
		if err := db.QueryRow("SELECT value from config where key = 'H_UI_WEB_PORT' limit 1").Scan(&result); err != nil {
			logrus.Errorf("sqlite exec err: %v", err)
			return errors.New("sqlite exec err")
		}

		if result != port {
			if tx := sqliteDB.Exec("UPDATE config set value = ? where key = 'H_UI_WEB_PORT'", port); tx.Error != nil {
				logrus.Errorf("sqlite exec err: %v", tx.Error)
				return errors.New("sqlite exec err")
			}
		}
	}
	return nil
}

// InitSqliteSchema opens the configured SQLite database and applies the same
// idempotent schema/default initialization used by the server. CLI commands
// that need the database but must not start HTTP, HY2, Xray, cron, or firewall
// services should use this entry point.
func InitSqliteSchema() error {
	if err := InitSqliteDB(); err != nil {
		return err
	}
	if err := sqliteInit(sqlInitStr); err != nil {
		_ = CloseSqliteDB()
		return err
	}
	if err := initSubscriptionTemplateConfig(); err != nil {
		_ = CloseSqliteDB()
		return err
	}
	if err := initXrayConfig(); err != nil {
		_ = CloseSqliteDB()
		return err
	}
	if err := initIndependentTrafficSecret(); err != nil {
		_ = CloseSqliteDB()
		return err
	}
	if err := initBandwidthSchema(); err != nil {
		_ = CloseSqliteDB()
		return err
	}
	if err := initAccountConsistencySchema(); err != nil {
		_ = CloseSqliteDB()
		return err
	}
	if err := initPanelAdmins(); err != nil {
		_ = CloseSqliteDB()
		return err
	}
	return nil
}

func initXrayConfig() error {
	defaults := map[string]string{
		constant.XrayDraftConfig:  fmt.Sprintf(`{"version":%q,"outbounds":[]}`, constant.XrayPinnedVersion),
		constant.XrayActiveConfig: "",
	}
	for key, value := range defaults {
		if tx := sqliteDB.Exec(`INSERT INTO config (key, value, remark)
			SELECT ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = ?)`, key, value, "Managed Xray outbound configuration", key); tx.Error != nil {
			logrus.Errorf("initialize xray config: %v", tx.Error)
			return errors.New("sqlite exec err")
		}
	}
	return nil
}

func initSubscriptionTemplateConfig() error {
	statements := []string{
		`INSERT INTO config (key, value, remark)
		 SELECT ?, COALESCE(NULLIF((SELECT value FROM config WHERE key = ?), ''), ?), ?
		 WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = ?)`,
		`INSERT INTO config (key, value, remark)
		 SELECT ?, ?, ?
		 WHERE NOT EXISTS (SELECT 1 FROM config WHERE key = ?)`,
	}
	args := [][]interface{}{
		{constant.SubscriptionNodeNameTemplate, constant.Hysteria2ConfigRemark, "Hysteria2", "Subscription node name template", constant.SubscriptionNodeNameTemplate},
		{constant.SubscriptionServerTemplate, "{SERVER_IP}", "Subscription server address template", constant.SubscriptionServerTemplate},
	}
	for i, statement := range statements {
		if tx := sqliteDB.Exec(statement, args[i]...); tx.Error != nil {
			logrus.Errorf("initialize subscription template config: %v", tx.Error)
			return errors.New("sqlite exec err")
		}
	}
	return nil
}

func sqliteInit(sqlStr string) error {
	if sqliteDB != nil {
		sqls := strings.Split(strings.Replace(sqlStr, "\r\n", "\n", -1), ";\n")
		for _, s := range sqls {
			s = strings.TrimSpace(s)
			if s != "" {
				tx := sqliteDB.Exec(s)
				if tx.Error != nil && !strings.HasPrefix(tx.Error.Error(), "SQL logic error: duplicate column name") {
					logrus.Errorf("sqlite exec err: %v", tx.Error)
					return errors.New("sqlite exec err")
				}
			}
		}
	}
	return nil
}

func CloseSqliteDB() error {
	if sqliteDB != nil {
		db, err := sqliteDB.DB()
		if err != nil {
			logrus.Errorf("sqlite err: %v", err)
			return errors.New("sqlite err")
		}
		if err = db.Close(); err != nil {
			logrus.Errorf("sqlite close err: %v", err)
			return errors.New("sqlite close err")
		}
		sqliteDB = nil
	}
	return nil
}

func Paginate(pageNum *int64, pageSize *int64) func(db *gorm.DB) *gorm.DB {
	var num int64 = 1
	var size int64 = 10
	if pageNum != nil && *pageNum > 0 {
		num = *pageNum
	}
	if pageSize != nil && *pageSize > 0 {
		size = *pageSize
	}
	return func(db *gorm.DB) *gorm.DB {
		return db.Offset(int((num - 1) * size)).Limit(int(size))
	}
}
