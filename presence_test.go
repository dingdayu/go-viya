package viya

import (
	"encoding/json"
	"testing"
)

func TestComputeJobConditionCodePresence(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		want  int
		known bool
	}{
		{name: "missing", body: `{"id":"job-1","state":"completed"}`, want: 0, known: false},
		{name: "null", body: `{"id":"job-1","state":"completed","jobConditionCode":null}`, want: 0, known: false},
		{name: "zero", body: `{"id":"job-1","state":"completed","jobConditionCode":0}`, want: 0, known: true},
		{name: "nonzero", body: `{"id":"job-1","state":"completed","jobConditionCode":5}`, want: 5, known: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var job ComputeJob
			if err := json.Unmarshal([]byte(tc.body), &job); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if job.JobConditionCode != tc.want || job.JobConditionKnown != tc.known {
				t.Fatalf("code=%d known=%t, want code=%d known=%t", job.JobConditionCode, job.JobConditionKnown, tc.want, tc.known)
			}
		})
	}
}

func TestBatchJobReturnCodePresence(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		want  int
		known bool
	}{
		{name: "missing", body: `{"id":"job-1","state":"completed"}`, want: 0, known: false},
		{name: "null", body: `{"id":"job-1","state":"completed","returnCode":null}`, want: 0, known: false},
		{name: "zero", body: `{"id":"job-1","state":"completed","returnCode":0}`, want: 0, known: true},
		{name: "nonzero", body: `{"id":"job-1","state":"completed","returnCode":3}`, want: 3, known: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var job BatchJob
			if err := json.Unmarshal([]byte(tc.body), &job); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if job.ReturnCode != tc.want || job.ReturnCodeKnown != tc.known {
				t.Fatalf("code=%d known=%t, want code=%d known=%t", job.ReturnCode, job.ReturnCodeKnown, tc.want, tc.known)
			}
		})
	}
}

func TestComputeJobUnmarshalPreservesFields(t *testing.T) {
	var job ComputeJob
	if err := json.Unmarshal([]byte(`{"id":"job-1","sessionId":"s-1","name":"step","state":"completed","version":3}`), &job); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if job.ID != "job-1" || job.SessionID != "s-1" || job.Name != "step" || job.Version != 3 {
		t.Fatalf("unexpected job = %#v", job)
	}
}
