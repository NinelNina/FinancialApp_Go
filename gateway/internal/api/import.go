package api

import (
	"encoding/json"
	pb "gateway/ledger/v1"
	"io"
	"net/http"
	"strconv"
)

const maxWorkers = 32

func (h *Handler) ImportTransactions(w http.ResponseWriter, r *http.Request) {
	workers := 4
	if values, ok := r.URL.Query()["workers"]; ok {
		n, err := strconv.Atoi(values[0])
		if len(values) != 1 || err != nil || n < 1 || n > maxWorkers {
			writeError(w, 400, "workers must be an integer between 1 and "+strconv.Itoa(maxWorkers))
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
	items := make([]*pb.CreateTransactionRequest, len(rows))
	for i, row := range rows {
		if r.Context().Err() != nil {
			writeTimeout(w)
			return
		}
		items[i] = &pb.CreateTransactionRequest{}
		var req *CreateTransactionRequest
		if err := json.Unmarshal(row, &req); err == nil && req != nil {
			items[i].Transaction = ToTransaction(*req)
		}
	}
	summary, err := h.svc.ImportTransactions(r.Context(), &pb.ImportRequest{Items: items, Workers: int32(workers)})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	resp := ImportResponse{Accepted: summary.Accepted, Rejected: summary.Rejected, Errors: make([]ImportError, 0, len(summary.Errors))}
	for _, e := range summary.Errors {
		resp.Errors = append(resp.Errors, ImportError{Index: e.Index, Error: e.Error})
	}
	writeJSON(w, http.StatusOK, resp)
}
