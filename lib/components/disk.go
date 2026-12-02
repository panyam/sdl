package components

import (
	sc "github.com/panyam/sdl/lib/core"
	// Assuming metrics helpers are available via import or same package
	// "log" // If needed for warnings
)

// Predefined Outcome distributions for different profiles
var (
	ssdReadOutcomes  *Outcomes[sc.AccessResult]
	ssdWriteOutcomes *Outcomes[sc.AccessResult]
	hddReadOutcomes  *Outcomes[sc.AccessResult]
	hddWriteOutcomes *Outcomes[sc.AccessResult]
)

// Initialize the default profiles (called once, e.g., in an init function)
func init() {
	// --- SSD Profile ---
	ssdReadOutcomes = (&Outcomes[sc.AccessResult]{And: sc.AndAccessResults}).
		Add(0.95, sc.AccessResult{Success: true, Latency: Micros(100)}). // 95% very fast read (0.1 ms)
		Add(0.04, sc.AccessResult{Success: true, Latency: Micros(500)}). // 4% slightly slower (0.5 ms)
		Add(0.008, sc.AccessResult{Success: true, Latency: Millis(2)}).  // 0.8% slower (2 ms)
		Add(0.001, sc.AccessResult{Success: false, Latency: Millis(1)}). // 0.1% fast failure
		Add(0.001, sc.AccessResult{Success: false, Latency: Millis(5)})  // 0.1% slower failure

	ssdWriteOutcomes = (&Outcomes[sc.AccessResult]{And: sc.AndAccessResults}).
		Add(0.96, sc.AccessResult{Success: true, Latency: Micros(150)}). // 96% very fast write (0.15 ms)
		Add(0.03, sc.AccessResult{Success: true, Latency: Micros(800)}). // 3% slower (0.8 ms)
		Add(0.008, sc.AccessResult{Success: true, Latency: Millis(5)}).  // 0.8% much slower (5 ms)
		Add(0.001, sc.AccessResult{Success: false, Latency: Millis(1)}). // 0.1% fast failure
		Add(0.001, sc.AccessResult{Success: false, Latency: Millis(10)}) // 0.1% slower failure

	// --- HDD Profile ---
	hddReadOutcomes = (&Outcomes[sc.AccessResult]{And: sc.AndAccessResults}).
		Add(0.85, sc.AccessResult{Success: true, Latency: Millis(5)}).    // 85% typical read (5 ms - seek + transfer)
		Add(0.10, sc.AccessResult{Success: true, Latency: Millis(15)}).   // 10% slower seek/contention (15 ms)
		Add(0.04, sc.AccessResult{Success: true, Latency: Millis(100)}).  // 4% very slow (100 ms)
		Add(0.005, sc.AccessResult{Success: false, Latency: Millis(10)}). // 0.5% read failure
		Add(0.005, sc.AccessResult{Success: false, Latency: Millis(50)})  // 0.5% slower failure

	hddWriteOutcomes = (&Outcomes[sc.AccessResult]{And: sc.AndAccessResults}).
		Add(0.88, sc.AccessResult{Success: true, Latency: Millis(8)}).    // 88% typical write (8 ms)
		Add(0.08, sc.AccessResult{Success: true, Latency: Millis(25)}).   // 8% slower write (25 ms)
		Add(0.03, sc.AccessResult{Success: true, Latency: Millis(150)}).  // 3% very slow (150 ms)
		Add(0.005, sc.AccessResult{Success: false, Latency: Millis(10)}). // 0.5% write failure
		Add(0.005, sc.AccessResult{Success: false, Latency: Millis(50)})  // 0.5% slower failure
}

// Disk represents a storage device component
type Disk struct {
	// Attributes for a Disk component
	// These will be pointers to the shared predefined outcomes
	ReadOutcomes  *Outcomes[sc.AccessResult]
	WriteOutcomes *Outcomes[sc.AccessResult]
}

// Init initializes a Disk with default SSD profile.
func (d *Disk) Init() {
	d.ReadOutcomes = ssdReadOutcomes
	d.WriteOutcomes = ssdWriteOutcomes
}

// SetProfile sets the disk's performance profile.
// Supported profiles: "SSD" (default), "HDD".
func (d *Disk) SetProfile(profile string) {
	switch profile {
	case "HDD":
		d.ReadOutcomes = hddReadOutcomes
		d.WriteOutcomes = hddWriteOutcomes
	default:
		d.ReadOutcomes = ssdReadOutcomes
		d.WriteOutcomes = ssdWriteOutcomes
	}
}

// NewDisk creates and initializes a new Disk component.
// Optional profileName: "SSD" (default) or "HDD".
func NewDisk(profileName ...string) *Disk {
	d := &Disk{}
	d.Init()
	if len(profileName) > 0 {
		d.SetProfile(profileName[0])
	}
	return d
}

// Read returns the read performance profile for this disk.
// The returned Outcomes should generally not be modified directly by callers,
// treat it as read-only. Use Copy() if modification is needed.
func (d *Disk) Read() *Outcomes[sc.AccessResult] {
	return d.ReadOutcomes
}

// Write returns the write performance profile for this disk.
// The returned Outcomes should generally not be modified directly by callers,
// treat it as read-only. Use Copy() if modification is needed.
func (d *Disk) Write() *Outcomes[sc.AccessResult] {
	return d.WriteOutcomes
}

// A common operation where a page is read, some processing is done and written back
// Note: This operation creates copies internally and does not modify the Disk's base outcomes.
func (d *Disk) ReadProcessWrite(processingTime Duration) *Outcomes[sc.AccessResult] {
	// Important: Use the Read() and Write() methods which return the pointers.
	// The And/If functions work with these pointers but create *new* Outcomes instances,
	// they do not modify the original ReadOutcomes/WriteOutcomes.

	readOutcomes := d.Read()
	writeOutcomes := d.Write()

	if readOutcomes == nil || writeOutcomes == nil {
		// Handle error: disk not initialized?
		return nil
	}

	// Combine Read -> Write outcomes sequentially
	combined := sc.And(readOutcomes, writeOutcomes, func(readRes, writeRes sc.AccessResult) sc.AccessResult {
		// Final success requires both read and write to succeed
		// Final latency is sum of latencies
		return sc.AccessResult{
			Success: readRes.Success && writeRes.Success,
			Latency: readRes.Latency + writeRes.Latency,
		}
	})

	// Add the processing latency *only* to the successful outcomes of the combined Read+Write operation
	// Need to create a new Outcomes list for the result
	finalOutcomes := &Outcomes[sc.AccessResult]{And: combined.And}
	for _, bucket := range combined.Buckets {
		newValue := bucket.Value
		if newValue.Success { // If the combined read+write was successful
			newValue.Latency += processingTime
		}
		finalOutcomes.Buckets = append(finalOutcomes.Buckets, sc.Bucket[sc.AccessResult]{
			Weight: bucket.Weight,
			Value:  newValue,
		})
	}

	return finalOutcomes
}
