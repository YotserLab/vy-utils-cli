// tree.go — hierarchical view: sockets grouped under a process forest
// built by PPID walk (CLI-R12, PRT-R10).
package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// pnode is a process in the socket-owner forest (CLI-R12).
type pnode struct {
	pid      int32
	ppid     int32
	name     string
	socks    []socket
	children []*pnode
}

// buildForest groups sockets under their owning processes and links
// each process to the nearest ancestor that also owns sockets (CLI-R12).
func buildForest(socks []socket) []*pnode {
	nodes := map[int32]*pnode{}
	for _, s := range socks {
		if s.PID <= 0 {
			continue
		}
		n := nodes[s.PID]
		if n == nil {
			n = &pnode{pid: s.PID, ppid: s.PPid, name: s.Proc}
			nodes[s.PID] = n
		}
		n.socks = append(n.socks, s)
	}
	var roots []*pnode
	for _, n := range nodes {
		parent := findParent(n, nodes)
		if parent != nil {
			parent.children = append(parent.children, n)
		} else {
			roots = append(roots, n)
		}
	}
	byPid := func(a, b *pnode) bool { return a.pid < b.pid }
	sort.Slice(roots, func(i, j int) bool { return byPid(roots[i], roots[j]) })
	for _, n := range nodes {
		sort.Slice(n.children, func(i, j int) bool { return byPid(n.children[i], n.children[j]) })
		sort.Slice(n.socks, func(i, j int) bool { return n.socks[i].LPort < n.socks[j].LPort })
	}
	return roots
}

// findParent walks the PPID chain to the nearest ancestor owning sockets (CLI-R12).
func findParent(n *pnode, nodes map[int32]*pnode) *pnode {
	seen := map[int32]bool{n.pid: true}
	ppid := n.ppid
	for ppid > 1 && !seen[ppid] {
		seen[ppid] = true
		if p, ok := nodes[ppid]; ok {
			return p
		}
		next, err := procPpid(ppid)
		if err != nil {
			break
		}
		ppid = next
	}
	return nil
}

// sockLine renders one socket row inside the tree (CLI-R12).
func sockLine(s socket) string {
	if s.RPort != 0 {
		return fmt.Sprintf("%s %s:%d → %s:%d %s",
			s.Proto, s.LAddr, s.LPort, s.RAddr, s.RPort, s.State)
	}
	return fmt.Sprintf("%s %s:%d %s", s.Proto, s.LAddr, s.LPort, s.State)
}

// renderNode prints a process and its subtree (CLI-R12).
func renderNode(w io.Writer, n *pnode, prefix string, last bool, exe bool) {
	branch := "├── "
	next := prefix + "│   "
	if last {
		branch = "└── "
		next = prefix + "    "
	}
	label := n.name
	if exe && len(n.socks) > 0 && n.socks[0].Exe != "-" { // CLI-R13
		label = n.socks[0].Exe
	}
	fmt.Fprintf(w, "%s%s%d %s\n", prefix, branch, n.pid, label)
	items := len(n.socks) + len(n.children)
	i := 0
	for _, s := range n.socks {
		i++
		b := "├── "
		if i == items {
			b = "└── "
		}
		fmt.Fprintf(w, "%s%s%s\n", next, b, sockLine(s))
	}
	for j, c := range n.children {
		renderNode(w, c, next, i+j+1 == items, exe)
	}
}

// treeString renders the forest to a string for the GUI tree view (GUI-R03).
func treeString(socks []socket, exe bool) string {
	var b strings.Builder
	renderTree(socks, &b, exe)
	return b.String()
}

// renderTree prints the forest; sockets without a PID go under a "-" root (CLI-R12, CLI-R13).
func renderTree(socks []socket, w io.Writer, exe bool) {
	fmt.Fprintf(w, "vyport %s — %d socket(s)\n\n", version, len(socks))
	roots := buildForest(socks)
	for i, n := range roots {
		renderNode(w, n, "", i == len(roots)-1, exe)
	}
	var orphans []socket
	for _, s := range socks {
		if s.PID <= 0 {
			orphans = append(orphans, s)
		}
	}
	if len(orphans) > 0 {
		sort.Slice(orphans, func(i, j int) bool { return orphans[i].LPort < orphans[j].LPort })
		fmt.Fprintln(w, "-")
		for i, s := range orphans {
			b := "├── "
			if i == len(orphans)-1 {
				b = "└── "
			}
			fmt.Fprintf(w, "%s%s\n", b, sockLine(s))
		}
	}
}
