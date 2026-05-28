package retry

import (
	"log"
	"time"
)

func Do(name string, attempts int, delay time.Duration, fn func() error) error {
	var err error
	for i := 1; i <= attempts; i++ {
		err = fn()
		if err == nil {
			return nil
		}
		log.Printf("%s attempt %d/%d failed: %v", name, i, attempts, err)
		if i < attempts {
			time.Sleep(delay)
		}
	}
	return err
}
