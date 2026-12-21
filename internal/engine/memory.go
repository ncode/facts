package engine

import (
	"log/slog"
	"strconv"
	"strings"
)

type freeBSDMemoryInfo struct {
	System map[string]any
	Swap   map[string]any
}

type bsdMemoryInfo struct {
	System map[string]any
	Swap   map[string]any
}

type windowsMemory struct {
	TotalBytes     int
	AvailableBytes int
	UsedBytes      int
	Capacity       string
}

func parseWindowsMemory(input string, log *slog.Logger) windowsMemory {
	if strings.TrimSpace(input) == "" {
		log.Debug("Resolving memory facts failed")
		return windowsMemory{}
	}
	values := parseWindowsWMIValues(input)
	totalKB, err := strconv.Atoi(values["TotalVisibleMemorySize"])
	if err != nil || totalKB <= 0 {
		log.Debug("Available or Total bytes are zero could not proceed further")
		return windowsMemory{}
	}
	availableKB, err := strconv.Atoi(values["FreePhysicalMemory"])
	if err != nil || availableKB <= 0 {
		log.Debug("Available or Total bytes are zero could not proceed further")
		return windowsMemory{}
	}
	totalBytes := totalKB * 1024
	availableBytes := availableKB * 1024
	usedBytes := max(0, totalBytes-availableBytes)
	return windowsMemory{
		TotalBytes:     totalBytes,
		AvailableBytes: availableBytes,
		UsedBytes:      usedBytes,
		Capacity:       memoryCapacity(usedBytes, totalBytes),
	}
}

func probeTotalPhysicalMemoryBytes(s *Session) int64 {
	switch s.goos() {
	case "darwin":
		out := s.commandOutput("sysctl", "-n", "hw.memsize")
		if out == "" {
			return 0
		}
		value, err := strconv.ParseInt(strings.TrimSpace(out), 10, 0)
		if err != nil {
			return 0
		}
		return value
	case "freebsd":
		return freeBSDMemoryValue(s.cachedFreeBSDMemoryInfo().System, "total_bytes")
	case "netbsd", "openbsd", "dragonfly", "illumos":
		return freeBSDMemoryValue(s.cachedBSDMemoryInfo().System, "total_bytes")
	case "linux":
		return int64(parseLinuxMeminfoBytes(s.cachedLinuxMeminfo(), "MemTotal"))
	case "windows":
		return int64(s.cachedWindowsMemory().TotalBytes)
	case "plan9":
		return int64(parsePlan9SwapMemoryTotal(readText("/dev/swap", s.readFile)))
	}
	return 0
}

func probeAvailablePhysicalMemoryBytes(s *Session) int64 {
	switch s.goos() {
	case "darwin":
		out := s.commandOutput("vm_stat")
		if out == "" {
			return 0
		}
		return int64(parseDarwinVMStatAvailableBytes(out))
	case "freebsd":
		return freeBSDMemoryValue(s.cachedFreeBSDMemoryInfo().System, "available_bytes")
	case "netbsd", "openbsd", "dragonfly", "illumos":
		return freeBSDMemoryValue(s.cachedBSDMemoryInfo().System, "available_bytes")
	case "linux":
		return int64(parseLinuxMeminfoBytes(s.cachedLinuxMeminfo(), "MemAvailable"))
	case "windows":
		return int64(s.cachedWindowsMemory().AvailableBytes)
	default:
		return 0
	}
}

func probeTotalSwapMemoryBytes(s *Session) int64 {
	switch s.goos() {
	case "darwin":
		return int64(s.cachedDarwinSwapUsage().TotalBytes)
	case "freebsd":
		return freeBSDMemoryValue(s.cachedFreeBSDMemoryInfo().Swap, "total_bytes")
	case "netbsd", "openbsd", "dragonfly", "illumos":
		return freeBSDMemoryValue(s.cachedBSDMemoryInfo().Swap, "total_bytes")
	case "linux":
		return int64(parseLinuxMeminfoBytes(s.cachedLinuxMeminfo(), "SwapTotal"))
	default:
		return 0
	}
}

func probeAvailableSwapMemoryBytes(s *Session) int64 {
	switch s.goos() {
	case "darwin":
		return int64(s.cachedDarwinSwapUsage().AvailableBytes)
	case "freebsd":
		return freeBSDMemoryValue(s.cachedFreeBSDMemoryInfo().Swap, "available_bytes")
	case "netbsd", "openbsd", "dragonfly", "illumos":
		return freeBSDMemoryValue(s.cachedBSDMemoryInfo().Swap, "available_bytes")
	case "linux":
		return int64(parseLinuxMeminfoBytes(s.cachedLinuxMeminfo(), "SwapFree"))
	default:
		return 0
	}
}

func probeSwapEncrypted(s *Session) bool {
	if s.goos() == "darwin" {
		return s.cachedDarwinSwapUsage().Encrypted
	}
	if s.goos() == "freebsd" {
		value, _ := s.cachedFreeBSDMemoryInfo().Swap["encrypted"].(bool)
		return value
	}
	return false
}

func probeWindowsMemory(s *Session) windowsMemory {
	if s.goos() != "windows" {
		return windowsMemory{}
	}
	return parseWindowsMemory(windowsWMIOutput(s.commandOutput, "os", "FreePhysicalMemory,TotalVisibleMemorySize"), s.logr())
}

type darwinSwapUsage struct {
	TotalBytes     int
	UsedBytes      int
	AvailableBytes int
	Encrypted      bool
}

func probeFreeBSDMemoryInfo(s *Session) freeBSDMemoryInfo {
	if s.goos() != "freebsd" {
		return freeBSDMemoryInfo{}
	}
	return parseFreeBSDMemory(map[string]int64{
		"vm.stats.vm.v_page_size":    freeBSDSysctlInt(s, "vm.stats.vm.v_page_size"),
		"vm.stats.vm.v_page_count":   freeBSDSysctlInt(s, "vm.stats.vm.v_page_count"),
		"vm.stats.vm.v_active_count": freeBSDSysctlInt(s, "vm.stats.vm.v_active_count"),
		"vm.stats.vm.v_wire_count":   freeBSDSysctlInt(s, "vm.stats.vm.v_wire_count"),
	}, s.commandOutput("swapinfo", "-k"))
}

func probeBSDMemoryInfo(s *Session) bsdMemoryInfo {
	switch s.goos() {
	case "netbsd", "openbsd":
		values := map[string]int64{
			"hw.physmem": bsdSysctlInt(s, "hw.physmem64", "hw.physmem"),
		}
		for key, value := range parseBSDVMStatCounters(s.commandOutput("vmstat", "-s")) {
			values[key] = value
		}
		return parseBSDMemory(values, s.commandOutput("swapctl", "-sk"))
	case "dragonfly":
		values := map[string]int64{
			"hw.physmem": bsdSysctlInt(s, "hw.physmem"),
		}
		for key, value := range parseBSDVMStatCounters(s.commandOutput("vmstat", "-s")) {
			values[key] = value
		}
		return parseDragonFlyMemory(values, s.commandOutput("swapinfo", "-k"))
	case "illumos":
		return parseIllumosMemory(
			s.commandOutput("kstat", "-p", "unix:0:system_pages:physmem", "unix:0:system_pages:freemem"),
			s.commandOutput("pagesize"),
			s.commandOutput("swap", "-s"),
		)
	default:
		return bsdMemoryInfo{}
	}
}

func freeBSDSysctlInt(s *Session, name string) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(s.commandOutput("sysctl", "-n", name)), 10, 64)
	if err != nil {
		return 0
	}
	return value
}

func bsdSysctlInt(s *Session, names ...string) int64 {
	for _, name := range names {
		value, err := strconv.ParseInt(strings.TrimSpace(s.commandOutput("sysctl", "-n", name)), 10, 64)
		if err == nil && value > 0 {
			return value
		}
	}
	return 0
}

func freeBSDMemoryValue(values map[string]any, key string) int64 {
	switch v := values[key].(type) {
	case int:
		return int64(v)
	case int64:
		return v
	default:
		return 0
	}
}

func parseFreeBSDMemory(sysctlValues map[string]int64, swapinfoOutput string) freeBSDMemoryInfo {
	return freeBSDMemoryInfo{
		System: parseFreeBSDSystemMemory(sysctlValues),
		Swap:   parseFreeBSDSwapMemory(swapinfoOutput),
	}
}

func parseFreeBSDSystemMemory(values map[string]int64) map[string]any {
	pagesize := values["vm.stats.vm.v_page_size"]
	pageCount := values["vm.stats.vm.v_page_count"]
	if pagesize <= 0 || pageCount <= 0 {
		return nil
	}
	total := byteCount(pageCount, pagesize)
	used := byteCount(addByteCounts(values["vm.stats.vm.v_active_count"], values["vm.stats.vm.v_wire_count"]), pagesize)
	available := max(0, total-used)
	return map[string]any{
		"available_bytes": integerFact(available),
		"capacity":        memoryCapacity(used, total),
		"total_bytes":     integerFact(total),
		"used_bytes":      integerFact(used),
	}
}

func parseFreeBSDSwapMemory(input string) map[string]any {
	if input == "" {
		return nil
	}
	var total, used, available int64
	encrypted := true
	found := false
	for line := range strings.SplitSeq(input, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[0] == "Device" {
			continue
		}
		lineTotal, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue
		}
		lineUsed, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			continue
		}
		lineAvailable, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			continue
		}
		found = true
		total = addByteCounts(total, byteCount(lineTotal, 1024))
		used = addByteCounts(used, byteCount(lineUsed, 1024))
		available = addByteCounts(available, byteCount(lineAvailable, 1024))
		encrypted = encrypted && strings.HasSuffix(fields[0], ".eli")
	}
	if !found {
		return nil
	}
	capacity := memoryCapacity(used, total)
	if used == 0 {
		capacity = "0%"
	}
	return map[string]any{
		"available_bytes": integerFact(available),
		"capacity":        capacity,
		"encrypted":       encrypted,
		"total_bytes":     integerFact(total),
		"used_bytes":      integerFact(used),
	}
}

func parseBSDMemory(sysctlValues map[string]int64, swapOutput string) bsdMemoryInfo {
	return bsdMemoryInfo{
		System: parseBSDSystemMemory(sysctlValues),
		Swap:   parseBSDSwapMemory(swapOutput),
	}
}

func parseDragonFlyMemory(sysctlValues map[string]int64, swapOutput string) bsdMemoryInfo {
	return bsdMemoryInfo{
		System: parseBSDSystemMemory(sysctlValues),
		Swap:   parseFreeBSDSwapMemory(swapOutput),
	}
}

func parseIllumosMemory(kstatOutput, pagesizeOutput, swapOutput string) bsdMemoryInfo {
	pagesize := positiveInt(pagesizeOutput)
	pages := parseIllumosKstatInts(kstatOutput)
	system := map[string]any(nil)
	physmem, okPhysmem := pages["physmem"]
	freemem, okFreemem := pages["freemem"]
	if pagesize > 0 && okPhysmem && okFreemem && physmem > 0 && freemem >= 0 {
		total := physmem * pagesize
		available := freemem * pagesize
		used := max(0, total-available)
		system = map[string]any{
			"available_bytes": available,
			"capacity":        memoryCapacity(used, total),
			"total_bytes":     total,
			"used_bytes":      used,
		}
	}
	return bsdMemoryInfo{
		System: system,
		Swap:   parseIllumosSwapMemory(swapOutput),
	}
}

func parseIllumosKstatInts(input string) map[string]int {
	values := map[string]int{}
	for line := range strings.SplitSeq(input, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := fields[0]
		if i := strings.LastIndexByte(key, ':'); i >= 0 {
			key = key[i+1:]
		}
		value, err := strconv.Atoi(fields[1])
		if err == nil {
			values[key] = value
		}
	}
	return values
}

func parseBSDSystemMemory(values map[string]int64) map[string]any {
	total := values["hw.physmem"]
	pagesize, okPagesize := values["vmstat.bytes_per_page"]
	active, okActive := values["vmstat.pages_active"]
	wired, okWired := values["vmstat.pages_wired"]
	if total <= 0 || !okPagesize || !okActive || !okWired || pagesize <= 0 || active < 0 || wired < 0 {
		return nil
	}
	used := byteCount(addByteCounts(active, wired), pagesize)
	available := max(0, total-used)
	return map[string]any{
		"available_bytes": integerFact(available),
		"capacity":        memoryCapacity(used, total),
		"total_bytes":     integerFact(total),
		"used_bytes":      integerFact(used),
	}
}

func parseBSDVMStatCounters(input string) map[string]int64 {
	values := map[string]int64{}
	for line := range strings.Lines(input) {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		value, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		if len(fields) >= 4 && fields[1] == "bytes" && fields[2] == "per" && fields[3] == "page" {
			values["vmstat.bytes_per_page"] = value
			continue
		}
		if fields[1] != "pages" {
			continue
		}
		switch fields[2] {
		case "active":
			values["vmstat.pages_active"] = value
		case "wired":
			values["vmstat.pages_wired"] = value
		}
	}
	return values
}

func parseBSDSwapMemory(input string) map[string]any {
	fields := strings.Fields(input)
	if len(fields) < 7 || fields[0] != "total:" {
		return nil
	}
	total, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return nil
	}
	used, err := strconv.ParseInt(fields[4], 10, 64)
	if err != nil {
		return nil
	}
	available, err := strconv.ParseInt(fields[6], 10, 64)
	if err != nil {
		return nil
	}
	total = byteCount(total, 1024)
	used = byteCount(used, 1024)
	available = byteCount(available, 1024)
	return map[string]any{
		"available_bytes": integerFact(available),
		"capacity":        memoryCapacity(used, total),
		"total_bytes":     integerFact(total),
		"used_bytes":      integerFact(used),
	}
}

func parseIllumosSwapMemory(input string) map[string]any {
	fields := strings.Fields(strings.ReplaceAll(input, ",", ""))
	usedKB := 0
	availableKB := 0
	for i, field := range fields {
		switch field {
		case "used":
			if i > 0 {
				usedKB = parseIllumosKToken(fields[i-1])
			}
		case "available":
			if i > 0 {
				availableKB = parseIllumosKToken(fields[i-1])
			}
		}
	}
	if usedKB == 0 && availableKB == 0 {
		return nil
	}
	used := usedKB * 1024
	available := availableKB * 1024
	total := used + available
	return map[string]any{
		"available_bytes": available,
		"capacity":        memoryCapacity(used, total),
		"total_bytes":     total,
		"used_bytes":      used,
	}
}

func parseIllumosKToken(value string) int {
	value = strings.TrimSuffix(value, "k")
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

func probeDarwinSwapUsage(s *Session) darwinSwapUsage {
	if s.goos() != "darwin" {
		return darwinSwapUsage{}
	}
	return parseDarwinSwapUsage(s.commandOutput("sysctl", "-n", "vm.swapusage"))
}

func probeLinuxMeminfo(s *Session) string {
	data, err := s.readFile("/proc/meminfo")
	if err != nil {
		return ""
	}
	return string(data)
}

func parseLinuxMeminfoBytes(input, key string) int {
	value, ok := parseLinuxMeminfoValue(input, key)
	if ok || key != "MemAvailable" {
		return value
	}
	free, _ := parseLinuxMeminfoValue(input, "MemFree")
	buffers, _ := parseLinuxMeminfoValue(input, "Buffers")
	cached, _ := parseLinuxMeminfoValue(input, "Cached")
	return free + buffers + cached
}

func parseLinuxMeminfoValue(input, key string) (int, bool) {
	want := key + ":"
	for len(input) > 0 {
		line := input
		if before, after, ok := strings.Cut(input, "\n"); ok {
			line = before
			input = after
		} else {
			input = ""
		}
		if !strings.HasPrefix(line, want) {
			continue
		}
		value := strings.TrimLeft(line[len(want):], " \t")
		value, _, _ = strings.Cut(value, " ")
		value, _, _ = strings.Cut(value, "\t")
		kib, err := strconv.ParseInt(value, 10, 0)
		if err != nil {
			return 0, false
		}
		return int(kib * 1024), true
	}
	return 0, false
}

func parseDarwinVMStatAvailableBytes(input string) int {
	pageSize := 0
	freePages := 0
	for line := range strings.SplitSeq(input, "\n") {
		if value, ok := strings.CutPrefix(line, "Mach Virtual Memory Statistics: (page size of "); ok {
			value, _, _ = strings.Cut(value, " bytes)")
			pageSize, _ = strconv.Atoi(strings.TrimSpace(value))
			continue
		}
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "Pages free:"); ok {
			value = strings.Trim(strings.TrimSpace(value), ".")
			freePages, _ = strconv.Atoi(value)
		}
	}
	return pageSize * freePages
}

func parseDarwinSwapUsage(input string) darwinSwapUsage {
	fields := strings.Fields(input)
	usage := darwinSwapUsage{Encrypted: strings.Contains(input, "(encrypted)")}
	for i := 0; i+2 < len(fields); i++ {
		if fields[i+1] != "=" {
			continue
		}
		bytes := parseDarwinMemoryAmountBytes(fields[i+2])
		switch fields[i] {
		case "total":
			usage.TotalBytes = bytes
		case "used":
			usage.UsedBytes = bytes
		case "free":
			usage.AvailableBytes = bytes
		}
	}
	return usage
}

func parseDarwinMemoryAmountBytes(input string) int {
	if input == "" {
		return 0
	}
	unit := input[len(input)-1]
	number := input[:len(input)-1]
	value, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return 0
	}
	switch unit {
	case 'K':
		value *= 1024
	case 'M':
		value *= 1024 * 1024
	case 'G':
		value *= 1024 * 1024 * 1024
	default:
		parsed, err := strconv.ParseFloat(input, 64)
		if err != nil {
			return 0
		}
		value = parsed
	}
	return int(value)
}

// memoryCoreFacts assembles the memory category facts (system memory totals and
// usage plus swap totals, usage, capacity, and encryption state) for the
// current host.
func memoryCoreFacts(s *Session) []ResolvedFact {
	memoryTotalBytes := s.cachedTotalPhysicalMemoryBytes()
	if s.goos() == "plan9" {
		return plan9MemoryCoreFacts(int(memoryTotalBytes))
	}
	memoryAvailableBytes := s.cachedAvailablePhysicalMemoryBytes()
	memoryUsedBytes := max(0, memoryTotalBytes-memoryAvailableBytes)
	swapTotalBytes := s.cachedTotalSwapMemoryBytes()
	swapAvailableBytes := s.cachedAvailableSwapMemoryBytes()
	swapMemory := memorySwapValues(swapTotalBytes, swapAvailableBytes)
	var swapEncrypted any
	if swapMemory.totalBytes != nil {
		swapEncrypted = s.cachedSwapEncrypted()
	}
	return []ResolvedFact{
		{Name: "memory.system.available", Value: bytesToHumanReadable(memoryAvailableBytes)},
		{Name: "memory.system.available_bytes", Value: integerFact(memoryAvailableBytes)},
		{Name: "memory.system.capacity", Value: memoryCapacity(memoryUsedBytes, memoryTotalBytes)},
		{Name: "memory.system.total", Value: bytesToHumanReadable(memoryTotalBytes)},
		{Name: "memory.system.total_bytes", Value: integerFact(memoryTotalBytes)},
		{Name: "memory.system.used", Value: bytesToHumanReadable(memoryUsedBytes)},
		{Name: "memory.system.used_bytes", Value: integerFact(memoryUsedBytes)},
		{Name: "memory.swap.available", Value: swapMemory.available},
		{Name: "memory.swap.available_bytes", Value: swapMemory.availableBytes},
		{Name: "memory.swap.capacity", Value: swapMemory.capacity},
		{Name: "memory.swap.encrypted", Value: swapEncrypted},
		{Name: "memory.swap.total", Value: swapMemory.total},
		{Name: "memory.swap.total_bytes", Value: swapMemory.totalBytes},
		{Name: "memory.swap.used", Value: swapMemory.used},
		{Name: "memory.swap.used_bytes", Value: swapMemory.usedBytes},
	}
}
