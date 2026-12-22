// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

// pos-ext is the DogeGo point-of-sale subprocess.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"dogego/extensions/catalog/pos"
	"dogego/extensions/sdk"
)

// Pictures travel as base64 on one JSON line. 1.5 MiB of image is about 2 MiB of text.
const maxLineBytes = 8 << 20

type rpcReq struct {
	ID       uint64          `json:"id"`
	HostCall uint64          `json:"host_call"`
	HostResp uint64          `json:"host_resp"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params"`
}

var (
	svc      *pos.Service
	host     *remoteHost
	rpcCh    = make(chan rpcReq, 8)
	hostWait sync.Map
	payStop  chan struct{}
)

func main() {
	sdk.MaybeStandalone()
	go readStdinLoop()
	for req := range rpcCh {
		handle(req)
	}
}

func readStdinLoop() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 64*1024), maxLineBytes)
	for sc.Scan() {
		line := []byte(strings.TrimSpace(sc.Text()))
		if len(line) == 0 {
			continue
		}
		var req rpcReq
		if err := json.Unmarshal(line, &req); err != nil {
			writeErr(0, "bad json")
			continue
		}
		if req.HostResp != 0 {
			if ch, ok := hostWait.Load(req.HostResp); ok {
				if c, ok := ch.(chan []byte); ok {
					c <- append([]byte(nil), line...)
				}
			}
			continue
		}
		if req.HostCall != 0 {
			continue
		}
		rpcCh <- req
	}
	close(rpcCh)
}

func handle(req rpcReq) {
	switch req.Method {
	case "dogego_on_enable":
		dataDir := dataDirFrom(req.Params)
		host = newRemoteHost(dataDir)
		var err error
		svc, err = pos.New(dataDir, host)
		if err != nil {
			writeErr(req.ID, err.Error())
			return
		}
		svc.RestoreScreen()
		if payStop != nil {
			close(payStop)
		}
		payStop = make(chan struct{})
		svc.StartPaymentWatch(payStop)
		writeOK(req.ID, map[string]string{"status": "ready"})
	case "dogego_on_disable":
		if payStop != nil {
			close(payStop)
			payStop = nil
		}
		if svc != nil {
			svc.StopScreen()
		}
		svc = nil
		writeOK(req.ID, map[string]string{"status": "bye"})
	case "info", "ui_status":
		needSvc(req, func() { writeOK(req.ID, svc.Snapshot()) })
	case "addcategory":
		needSvc(req, func() {
			out, err := svc.AddCategoryFields(paramObject(req.Params))
			writeResult(req.ID, out, err)
		})
	case "editcategory":
		needSvc(req, func() {
			out, err := svc.EditCategory(paramObject(req.Params))
			writeResult(req.ID, out, err)
		})
	case "renamecategory":
		needSvc(req, func() {
			p := paramObject(req.Params)
			out, err := svc.RenameCategory(strField(p, "id"), strField(p, "name"))
			writeResult(req.ID, out, err)
		})
	case "removecategory":
		needSvc(req, func() {
			out, err := svc.RemoveCategory(strField(paramObject(req.Params), "id"))
			writeResult(req.ID, out, err)
		})
	case "addproduct":
		needSvc(req, func() {
			out, err := svc.AddProduct(paramObject(req.Params))
			writeResult(req.ID, out, err)
		})
	case "editproduct":
		needSvc(req, func() {
			out, err := svc.EditProduct(paramObject(req.Params))
			writeResult(req.ID, out, err)
		})
	case "removeproduct":
		needSvc(req, func() {
			out, err := svc.RemoveProduct(strField(paramObject(req.Params), "id"))
			writeResult(req.ID, out, err)
		})
	case "addtoticket":
		needSvc(req, func() {
			p := paramObject(req.Params)
			out, err := svc.AddToTicket(strField(p, "product_id"), wholeNumber(p["qty"]))
			writeResult(req.ID, out, err)
		})
	case "clearticket":
		needSvc(req, func() {
			out, err := svc.ClearTicket()
			writeResult(req.ID, out, err)
		})
	case "charge":
		needSvc(req, func() {
			out, err := svc.Charge(strField(paramObject(req.Params), "note"))
			writeResult(req.ID, out, err)
		})
	case "checkpayments":
		needSvc(req, func() {
			out, err := svc.CheckPayments()
			writeResult(req.ID, out, err)
		})
	case "cancelorder":
		needSvc(req, func() {
			out, err := svc.CancelOrder(strField(paramObject(req.Params), "id"))
			writeResult(req.ID, out, err)
		})
	case "setconfig":
		needSvc(req, func() {
			out, err := svc.SetConfig(paramObject(req.Params))
			writeResult(req.ID, out, err)
		})
	case "httphandle":
		needSvc(req, func() {
			writeOK(req.ID, svc.HandleHTTP(paramObject(req.Params)))
		})
	default:
		writeErr(req.ID, "unknown method "+req.Method)
	}
}

func dataDirFrom(params json.RawMessage) string {
	dataDir := strings.TrimSpace(os.Getenv("DOGEGO_EXT_DATA_DIR"))
	if dataDir == "" {
		dataDir = strings.TrimSpace(os.Getenv("DOGEGO_DATA_DIR"))
	}
	if meta := firstObject(params); meta != nil {
		if d, ok := meta["data_dir"].(string); ok && strings.TrimSpace(d) != "" {
			dataDir = strings.TrimSpace(d)
		}
	}
	return dataDir
}

func needSvc(req rpcReq, fn func()) {
	if svc == nil {
		writeErr(req.ID, "extension not enabled")
		return
	}
	fn()
}

func writeResult(id uint64, out map[string]interface{}, err error) {
	if err != nil {
		writeErr(id, err.Error())
		return
	}
	writeOK(id, out)
}

func writeOK(id uint64, result interface{}) {
	raw, _ := json.Marshal(map[string]interface{}{"id": id, "result": result})
	fmt.Println(string(raw))
}

func writeErr(id uint64, msg string) {
	raw, _ := json.Marshal(map[string]interface{}{"id": id, "error": msg})
	fmt.Println(string(raw))
}

type remoteHost struct {
	nextHost atomic.Uint64
}

func newRemoteHost(dataDir string) *remoteHost {
	_ = dataDir
	return &remoteHost{}
}

func (h *remoteHost) BindCustomerScreen(port int, on bool) (string, error) {
	out, err := h.hostCall("bind_shop", port, on)
	if err != nil {
		return "", err
	}
	m, _ := out.(map[string]interface{})
	urls, _ := m["urls"].(string)
	return urls, nil
}

func (h *remoteHost) CallWalletRPC(method string, params []json.RawMessage) (interface{}, error) {
	args := []interface{}{method}
	for _, p := range params {
		var v interface{}
		if json.Unmarshal(p, &v) == nil {
			args = append(args, v)
		} else {
			args = append(args, json.RawMessage(p))
		}
	}
	return h.hostCall("wallet_call", args...)
}

func (h *remoteHost) hostCall(method string, params ...interface{}) (interface{}, error) {
	id := h.nextHost.Add(1)
	ch := make(chan []byte, 1)
	hostWait.Store(id, ch)
	defer hostWait.Delete(id)
	req := map[string]interface{}{"host_call": id, "method": method, "params": params}
	raw, _ := json.Marshal(req)
	fmt.Println(string(raw))
	line := <-ch
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return nil, fmt.Errorf("%s", resp.Error)
	}
	if len(resp.Result) == 0 || string(resp.Result) == "null" {
		return nil, nil
	}
	var out interface{}
	if err := json.Unmarshal(resp.Result, &out); err != nil {
		return string(resp.Result), nil
	}
	return out, nil
}

func firstObject(params json.RawMessage) map[string]interface{} {
	if len(params) == 0 {
		return nil
	}
	var m map[string]interface{}
	if json.Unmarshal(params, &m) == nil && m != nil {
		return m
	}
	var arr []json.RawMessage
	if json.Unmarshal(params, &arr) == nil && len(arr) > 0 {
		_ = json.Unmarshal(arr[0], &m)
		return m
	}
	return nil
}

func paramObject(params json.RawMessage) map[string]interface{} {
	if m := firstObject(params); m != nil {
		return m
	}
	return map[string]interface{}{}
}

func strField(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func wholeNumber(v interface{}) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case string:
		n := 0
		fmt.Sscanf(strings.TrimSpace(t), "%d", &n)
		return n
	default:
		return 0
	}
}
