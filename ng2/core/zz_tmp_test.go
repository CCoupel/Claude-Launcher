package core

import "time"

func init() { companionCreateWait, companionPollEvery = 1*time.Second, 50*time.Millisecond }
