package engine

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"
)

func TestBSDSizing(t *testing.T) {
	if os.Getenv("FACTS_EXPECT_32BIT") == "1" && strconv.IntSize != 32 {
		t.Fatal("fixture must run in a 32-bit process")
	}
	check := func(name string, got any, want string) {
		t.Helper()
		if text := fmt.Sprint(got); text != want {
			t.Errorf("%s = %s, want %s", name, text, want)
		}
	}
	const disklabel = "bytes/sector: 512\ntotal sectors: 33554432\n a: 33554432 0 4.2BSD\n"
	disk := parseBSDDisklabelDisk(disklabel)
	partition := parseBSDDisklabelPartitions("sd0", disklabel)["/dev/sd0a"].(map[string]any)
	wedge := parseNetBSDDkctlWedges("dk0: data, 33554432 blocks at 0, type: ffs", 512)["/dev/dk0"].(map[string]any)
	const geom = `<mesh>
<class><name>DISK</name><geom><provider><name>ada0</name><mediasize>17179869184</mediasize></provider></geom></class>
<class><name>PART</name><geom><provider><name>ada0p1</name><mediasize>17179869184</mediasize></provider></geom></class>
</mesh>`
	geomDisk := parseFreeBSDGeomDisks(geom)["ada0"].(map[string]any)
	geomPartition := parseFreeBSDGeomPartitions(geom)["ada0p1"].(map[string]any)
	for name, values := range map[string]map[string]any{
		"disklabel disk": disk, "OpenBSD partition": partition, "NetBSD wedge": wedge,
		"FreeBSD GEOM disk": geomDisk, "FreeBSD GEOM partition": geomPartition,
	} {
		check(name, values["size_bytes"], "17179869184")
		check(name+" display", values["size"], "16.00 GiB")
	}
	swap := parseBSDSwapMemory("total: 3145728 1K-blocks allocated, 1048576 used, 2097152 available")
	freeSwap := parseFreeBSDSwapMemory("Device 1K-blocks Used Avail Capacity\n/dev/fixture 3145728 1048576 2097152 33%")
	check("BSD swap", swap["total_bytes"], "3221225472")
	check("FreeBSD swap", freeSwap["total_bytes"], "3221225472")
	check("FreeBSD swap capacity", freeSwap["capacity"], "33.33%")
	memory := parseFreeBSDSystemMemory(map[string]int64{
		"vm.stats.vm.v_page_size":    4096,
		"vm.stats.vm.v_page_count":   786432,
		"vm.stats.vm.v_active_count": 128000,
		"vm.stats.vm.v_wire_count":   128000,
	})
	check("FreeBSD physical memory", memory["total_bytes"], "3221225472")
	for _, target := range []string{"OpenBSD", "NetBSD"} {
		physical := parseBSDSystemMemory(map[string]int64{
			"hw.physmem": 3221225472, "vmstat.bytes_per_page": 4096,
			"vmstat.pages_active": 131072, "vmstat.pages_wired": 131072,
		})
		check(target+" physical memory", physical["total_bytes"], "3221225472")
		check(target+" memory capacity", physical["capacity"], "33.33%")
	}
	tooLarge := parseBSDDisklabelDisk("bytes/sector: 4096\ntotal sectors: 9223372036854775807")
	check("unrepresentable disk", tooLarge["size_bytes"], fmt.Sprint(int64(math.MaxInt64)))
}
