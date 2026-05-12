package storage

import "time"

type Device struct {
	MAC       string    `db:"mac" json:"mac"`
	IP        string    `db:"ip" json:"ip"`
	Hostname  string    `db:"hostname" json:"hostname"`
	Interface string    `db:"interface" json:"interface"`
	Online    bool      `db:"online" json:"online"`
	FirstSeen time.Time `db:"first_seen" json:"first_seen"`
	LastSeen  time.Time `db:"last_seen" json:"last_seen"`
}

func (db *DB) UpsertDevice(d *Device) error {
	_, err := db.Exec(
		`INSERT INTO devices (mac, ip, hostname, interface, online, first_seen, last_seen)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET
		   ip = excluded.ip,
		   hostname = CASE WHEN excluded.hostname != '' THEN excluded.hostname ELSE devices.hostname END,
		   interface = CASE WHEN excluded.interface != '' THEN excluded.interface ELSE devices.interface END,
		   online = excluded.online,
		   last_seen = excluded.last_seen`,
		d.MAC, d.IP, d.Hostname, d.Interface, d.Online, d.FirstSeen, d.LastSeen,
	)
	return err
}

func (db *DB) GetDevices() ([]Device, error) {
	var devices []Device
	err := db.Select(&devices, "SELECT * FROM devices ORDER BY last_seen DESC")
	if devices == nil {
		devices = []Device{}
	}
	return devices, err
}

func (db *DB) MarkAllDevicesOffline() error {
	_, err := db.Exec("UPDATE devices SET online = false")
	return err
}
