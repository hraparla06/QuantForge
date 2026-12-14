package ledger

import (
	"bytes"
	"encoding/json"
)

// Opening events preserve an explicit zero cost basis in the journal.
func (e Event) MarshalJSON() ([]byte, error) {
	type fields Event
	var amount *int64
	if e.Kind == Opening || e.Amount != 0 {
		amount = &e.Amount
	}
	return json.Marshal(struct {
		fields
		Amount *int64 `json:"amount,omitempty"`
	}{fields(e), amount})
}

func (e *Event) UnmarshalJSON(data []byte) error {
	type fields Event
	var record struct {
		fields
		Amount *int64 `json:"amount"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil {
		return err
	}
	if record.Kind == Opening && record.Amount == nil {
		return ErrInvalid
	}
	*e = Event(record.fields)
	if record.Amount != nil {
		e.Amount = *record.Amount
	}
	return nil
}
