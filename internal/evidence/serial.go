package evidence

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"time"
)

// ReadSerial returns the machine's serial number. It is only called with
// --include-serial; a var so tests never run system_profiler.
var ReadSerial = func() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "system_profiler", "SPHardwareDataType", "-json").Output()
	if err != nil {
		return "", err
	}
	return parseSerial(out)
}

func parseSerial(data []byte) (string, error) {
	var doc struct {
		Hardware []struct {
			Serial string `json:"serial_number"`
		} `json:"SPHardwareDataType"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", err
	}
	if len(doc.Hardware) == 0 || doc.Hardware[0].Serial == "" {
		return "", errors.New("serial number not reported")
	}
	return doc.Hardware[0].Serial, nil
}
