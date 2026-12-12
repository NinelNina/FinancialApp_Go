package api

import (
	"encoding/json"
	"io"
	"ledger/service"
	"net/http"
	"strconv"
)

func (h *Handler) ImportTransactions(w http.ResponseWriter, r *http.Request) {
	workers := service.DefaultWorkers
	if values, ok := r.URL.Query()["workers"]; ok {
		n, err := strconv.Atoi(values[0])
		if len(values) != 1 || err != nil || n < 1 || n > service.MaxWorkers {
			writeError(w, 400, "workers must be an integer between 1 and "+strconv.Itoa(service.MaxWorkers))
			return
		}
		workers = n
	}
	var rows []json.RawMessage
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&rows); err != nil || rows == nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		writeError(w, http.StatusBadRequest, "expected a JSON array of transactions")
		return
	}
	items := make([]service.ImportItem, len(rows))
	for i, row := range rows {
		if r.Context().Err() != nil {
			writeTimeout(w)
			return
		}
		var req *CreateTransactionRequest
		if err := json.Unmarshal(row, &req); err != nil || req == nil {
			items[i].ParseError = service.ValidationError{Message: "invalid transaction object"}
			continue
		}
		tx, err := ToTransaction(*req)
		if err != nil {
			items[i].ParseError = service.ValidationError{Message: "date must be a valid date (YYYY-MM-DD)"}
			continue
		}
		items[i].Transaction = tx
	}
	summary, err := h.svc.ImportTransactions(r.Context(), items, workers)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}
