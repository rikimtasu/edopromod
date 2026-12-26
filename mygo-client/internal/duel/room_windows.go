//go:build windows

package duel

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"edopromod/mygo-client/internal/data"
)

// HostedRoomOptions describes the classic 1-vs-1 server shipped in the
// Fluorohydride profile. A zero port asks the OS for an available port.
type HostedRoomOptions struct {
	Port     int
	Password string
	Banlist  string
	Single   bool
	Public   bool
}

type roomProcess struct {
	port  int
	owner string
	cmd   *exec.Cmd
	job   *sidecarJob
	done  chan struct{}
}

func (p *roomProcess) close() {
	if p.job != nil {
		p.job.Close()
	}
	_ = p.cmd.Process.Kill()
	<-p.done
}

func startRoomProcess(root string, db *data.CardDB, opts HostedRoomOptions) (*roomProcess, error) {
	if opts.Port < 0 || opts.Port > 65535 {
		return nil, fmt.Errorf("invalid room port")
	}
	if len(utf16.Encode([]rune(opts.Password))) > 19 || strings.ContainsRune(opts.Password, 0) {
		return nil, fmt.Errorf("room password must fit in 19 UTF-16 characters")
	}
	list := db.FindBanlist(opts.Banlist)
	if list == nil || list.Whitelist {
		return nil, fmt.Errorf("choose an available YGOPro forbidden list")
	}
	profile, err := filepath.Abs(filepath.Join(root, "profiles", "ygopro"))
	if err != nil {
		return nil, err
	}
	for _, file := range []string{"ygopro-room.exe", "ocgcore_ygopro64.dll", "script/constant.lua", "script/utility.lua"} {
		if st, err := os.Stat(filepath.Join(profile, file)); err != nil || st.IsDir() {
			return nil, fmt.Errorf("hosting requires profiles/ygopro/%s", file)
		}
	}
	// Pin this launch's profile before the host opens its own DLL and scripts.
	if _, err := LoadYGOProCore(root); err != nil {
		return nil, err
	}
	// The server reads the list before it prints its bound port. Give each
	// instance a private file, leaving the user's installed lflist intact.
	f, err := os.CreateTemp(profile, "room-*.conf")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(encodeBanlist("Hosted match", list))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	index, mode := "0", "1"
	if list.Hash == 0 {
		index = "-1"
	}
	if opts.Single {
		mode = "0"
	}
	// OCG pool, MR5, standard deck checks and shuffling, 8000 LP, 5/1.
	cmd := exec.Command(filepath.Join(profile, "ygopro-room.exe"), strconv.Itoa(opts.Port), index, "0", mode, "5", "F", "F", "8000", "5", "1", "180", "0")
	cmd.Dir = profile
	configureHiddenCmd(cmd)
	p := &roomProcess{cmd: cmd, owner: generateRandomPass(18), done: make(chan struct{})}
	for _, value := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(value), "EDOPROMOD_ROOM_") {
			cmd.Env = append(cmd.Env, value)
		}
	}
	cmd.Env = append(cmd.Env, "EDOPROMOD_ROOM_OWNER="+p.owner, "EDOPROMOD_ROOM_PASS="+opts.Password, "EDOPROMOD_ROOM_LIST="+filepath.Base(f.Name()), "EDOPROMOD_ROOM_HASH="+strconv.FormatUint(uint64(list.Hash), 10))
	if opts.Public {
		cmd.Env = append(cmd.Env, "EDOPROMOD_ROOM_PUBLIC=1")
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	p.job = attachProcessToKillJob(cmd.Process.Pid)
	ready := make(chan int, 1)
	go func() {
		reader := bufio.NewScanner(stdout)
		if reader.Scan() {
			port, _ := strconv.Atoi(strings.TrimSpace(reader.Text()))
			ready <- port
		}
		for reader.Scan() {
		}
		_ = cmd.Wait()
		close(p.done)
	}()
	select {
	case port := <-ready:
		if port > 0 && port <= 65535 && (opts.Port == 0 || port == opts.Port) {
			p.port = port
			return p, nil
		}
	case <-p.done:
	case <-time.After(15 * time.Second):
	}
	p.close()
	return nil, fmt.Errorf("could not start YGOPro room on port %d; check the port, profile and banlist", opts.Port)
}

// StartHostedRoom connects the owner through the same YGOPro protocol as a
// remote guest. The owner's seat is reserved until the first successful join.
func StartHostedRoom(root string, db *data.CardDB, opts HostedRoomOptions, player string, deck *data.Deck, onChange func(), dispatch func(func())) (*Session, error) {
	p, err := startRoomProcess(root, db, opts)
	if err != nil {
		return nil, err
	}
	s, err := StartOnlineWithDispatch(db, "YGOPro · "+opts.Banlist, "127.0.0.1", p.port, 0, p.owner, true, player, deck, onChange, dispatch, nil, SrvProClientVersion)
	if err != nil {
		p.close()
		return nil, err
	}
	s.mu.Lock()
	s.hostedRoom = p
	s.HostedPort = p.port
	s.mu.Unlock()
	return s, nil
}
