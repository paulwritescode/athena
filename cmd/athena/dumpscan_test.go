package main

import (
	"strings"
	"testing"
)

func TestScanDumpAcceptsWhatBackupWrites(t *testing.T) {
	dump := "-- MariaDB dump 10.19\n" +
		"/*M!999999\\- enable the sandbox mode */\n" +
		"/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;\n" +
		"DROP TABLE IF EXISTS `notes`;\n" +
		"CREATE TABLE `notes` (`id` int, `body` text) ENGINE=InnoDB;\n" +
		"INSERT INTO `notes` VALUES (1,'use other_db; DROP DATABASE x; -- not code'),(2,\"CREATE DATABASE y;\"),(3,'it''s \\' USE z;');\n" +
		"# a comment with USE inside\n" +
		"/* USE hidden; */\n" +
		"DELIMITER ;;\nCREATE TRIGGER t BEFORE INSERT ON `notes` FOR EACH ROW SET NEW.id = IFNULL(database(), 1) - 1;;\nDELIMITER ;\n"
	if err := scanDumpForSwitching(strings.NewReader(dump)); err != nil {
		t.Fatalf("a normal dump was refused: %v", err)
	}
}

func TestScanDumpRefusesDatabaseSwitching(t *testing.T) {
	for name, dump := range map[string]string{
		"use":                 "USE other_db;\n",
		"lower case use":      "select 1;\nuse other_db;\n",
		"use after a comment": "-- x\n/* y */ USE `other_db`;\n",
		"connect":             "CONNECT other_db;\n",
		"source":              "SOURCE /etc/passwd;\n",
		"create database":     "CREATE DATABASE other_db;\n",
		"create schema":       "create  schema other_db;\n",
		"create or replace":   "CREATE OR REPLACE DATABASE other_db;\n",
		"drop database":       "DROP DATABASE gravitus;\n",
		"drop schema":         "DROP SCHEMA IF EXISTS gravitus;\n",
		"alter database":      "ALTER DATABASE gravitus CHARACTER SET latin1;\n",
		"conditional comment": "/*!50000 USE other_db */;\n",
		"client use command":  "\\u other_db\n",
		"client shell":        "\\! rm -rf /\n",
		"use after delimiter": "DELIMITER //\nUSE other_db//\n",
		"bare delimiter":      "DELIMITER\nUSE other_db;\n",
		"unterminated string": "INSERT INTO t VALUES ('abc;\n",
		"unterminated block":  "/* never closed\n",
	} {
		if err := scanDumpForSwitching(strings.NewReader(dump)); err == nil {
			t.Errorf("%s: dump was accepted", name)
		} else if strings.Contains(err.Error(), "other_db") || strings.Contains(err.Error(), "gravitus") {
			t.Errorf("%s: error repeats file content: %v", name, err)
		}
	}
}

func TestScanDumpNamesTheLine(t *testing.T) {
	err := scanDumpForSwitching(strings.NewReader("SELECT 1;\nSELECT 2;\nUSE x;\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("err = %v", err)
	}
}
