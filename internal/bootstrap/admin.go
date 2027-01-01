package bootstrap

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

func configuredAdminID() (int64, error) {
	value := strings.TrimSpace(os.Getenv("TG_ADMIN_ID"))
	if value == "" {
		return 0, errors.New("TG_ADMIN_ID is required")
	}
	id, err := strconv.ParseUint(value, 10, 52)
	if err != nil || value[0] == '0' {
		return 0, errors.New("TG_ADMIN_ID must be a positive decimal Telegram user ID without leading zeros and within the supported range")
	}
	return int64(id), nil
}
