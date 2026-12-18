// Package cli implements the tutor-server command-line administration surface:
// argument parsing, interactive prompts, and SQLite user/profile operations.
package cli

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"golang.org/x/term"

	ai "tutor-server/internal/ai/providers"
	"tutor-server/internal/config"
	"tutor-server/internal/users"
)

// Command identifiers returned by Parse.
const (
	CommandServe       = "serve"
	CommandAuthChatGpt = "auth-chatgpt"
)

// Usage is the exact command-line usage string.
const Usage = "usage: tutor-server [user <create|set-password|set-avatar|disable|enable|set-role> <username> [role|avatar] | user list | auth chatgpt --no-browser]"

// Parse interprets the command-line arguments after the program name.
func Parse(args []string) (command string, rest []string, err error) {
	if len(args) == 0 {
		return CommandServe, nil, nil
	}
	if len(args) == 3 && args[0] == "auth" && args[1] == "chatgpt" && args[2] == "--no-browser" {
		return CommandAuthChatGpt, nil, nil
	}
	if args[0] == "user" {
		switch args[1] {
		case "create", "set-password", "disable", "enable":
			if len(args) == 3 {
				return args[1], []string{args[2]}, nil
			}
		case "set-role":
			if len(args) == 4 && (args[3] == "admin" || args[3] == "learner") {
				return "set-role", []string{args[2], args[3]}, nil
			}
		case "set-avatar":
			if len(args) == 4 && users.ValidAvatar(args[3]) {
				return "set-avatar", []string{args[2], args[3]}, nil
			}
		case "list":
			if len(args) == 2 {
				return "list", nil, nil
			}
		}
	}
	return "", nil, errors.New(Usage)
}

// Prompt prints label and reads one line from stdin, trimming the trailing
// CRLF or LF.
func Prompt(label string) (string, error) {
	fmt.Print(label)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// PromptPassword prints label and reads a password without echo, preferring
// /dev/tty and falling back to stdin.
func PromptPassword(label string) (string, error) {
	fmt.Print(label)
	var password []byte
	var err error
	tty, ttyErr := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if ttyErr == nil {
		password, err = term.ReadPassword(int(tty.Fd()))
		tty.Close()
	} else {
		password, err = term.ReadPassword(int(os.Stdin.Fd()))
	}
	fmt.Println()
	if err != nil {
		return "", err
	}
	return string(password), nil
}

// ParseProfile validates the four profile fields against their registries and
// returns a complete profile, or an "invalid profile" error.
func ParseProfile(language, age, sex, avatar string) (users.UserProfile, error) {
	if _, ok := users.LanguageFromCode(language); !ok {
		return users.UserProfile{}, errors.New("invalid profile")
	}
	ageValue, err := strconv.ParseInt(age, 10, 64)
	if err != nil {
		return users.UserProfile{}, errors.New("invalid profile")
	}
	if sex != string(users.Male) && sex != string(users.Female) {
		return users.UserProfile{}, errors.New("invalid profile")
	}
	if !users.ValidAvatar(avatar) {
		return users.UserProfile{}, errors.New("invalid profile")
	}
	return users.UserProfile{Language: language, Age: ageValue, Sex: users.Sex(sex), Avatar: &avatar}, nil
}

// RunAdmin dispatches a user administration command, prompting for any
// required input and printing the outcome.
func RunAdmin(db *sql.DB, configPath string, cfg *config.Config, command string, rest []string) error {
	switch command {
	case "create":
		language, err := Prompt("Language (ro, en, de, fr, es, it, pt, pl, nl, hu): ")
		if err != nil {
			return err
		}
		age, err := Prompt("Age: ")
		if err != nil {
			return err
		}
		sex, err := Prompt("Sex (male/female): ")
		if err != nil {
			return err
		}
		avatar, err := Prompt("Avatar (boy01, boy02, boy03, boy04, boy05, girl01, girl02, girl03, girl04, girl05): ")
		if err != nil {
			return err
		}
		password, err := PromptPassword("Password: ")
		if err != nil {
			return err
		}
		confirm, err := PromptPassword("Confirm password: ")
		if err != nil {
			return err
		}
		if password != confirm {
			return errors.New("passwords do not match")
		}
		profile, err := ParseProfile(language, age, sex, avatar)
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := users.Create(tx, rest[0], password, users.RoleLearner, profile, true); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		fmt.Printf("User created: %s\n", rest[0])
	case "set-password":
		password, err := PromptPassword("Password: ")
		if err != nil {
			return err
		}
		confirm, err := PromptPassword("Confirm password: ")
		if err != nil {
			return err
		}
		if password != confirm {
			return errors.New("passwords do not match")
		}
		if err := users.SetPassword(db, rest[0], password); err != nil {
			return err
		}
		fmt.Printf("Password updated: %s\n", rest[0])
	case "set-avatar":
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := users.SetAvatar(tx, rest[0], rest[1]); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		fmt.Printf("Avatar updated: %s\n", rest[0])
	case "set-role":
		user, err := users.FindForLogin(db, rest[0])
		if err != nil {
			return err
		}
		if err := users.SetRole(db, user.ID, rest[1]); err != nil {
			return err
		}
		fmt.Printf("Role updated: %s\n", rest[0])
	case "disable":
		if err := users.SetDisabled(db, rest[0], true); err != nil {
			return err
		}
		fmt.Printf("User disabled: %s\n", rest[0])
	case "enable":
		if err := users.SetDisabled(db, rest[0], false); err != nil {
			return err
		}
		fmt.Printf("User enabled: %s\n", rest[0])
	case "list":
		return printUserList(os.Stdout, db)
	default:
		return errors.New(Usage)
	}
	return nil
}

// printUserList writes the local accounts table to w, one tab-aligned row per
// user, or "No users." when the database holds no accounts.
func printUserList(w io.Writer, db *sql.DB) error {
	accounts, err := users.ListUsers(db)
	if err != nil {
		return err
	}
	if len(accounts) == 0 {
		_, err := fmt.Fprintln(w, "No users.")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 1, ' ', 0)
	fmt.Fprintln(tw, "ID\tUSERNAME\tROLE\tSTATUS\tLANGUAGE\tAGE\tAVATAR")
	for _, account := range accounts {
		status := "active"
		if account.Disabled {
			status = "disabled"
		} else if !account.Approved {
			status = "pending"
		}
		avatar := "-"
		if account.Avatar != nil {
			avatar = *account.Avatar
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%d\t%s\n", account.ID, account.Username, account.Role, status, account.Language, account.Age, avatar)
	}
	return tw.Flush()
}

// RunAuth runs the ChatGPT Subscription headless authentication flow.
func RunAuth(configPath string, cfg *config.Config) error {
	return ai.Authenticate(cfg, configPath)
}
