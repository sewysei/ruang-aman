package database

import (
	"database/sql"
	"embed"
	"encoding/csv"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"ruangaman/internal/models"
)

//go:embed data/provinces.csv data/cities.csv
var regionSeed embed.FS

func nullableString(value string) interface{} {
	if value == "" {
		return nil
	}
	return value
}

func readRegionCSV(file string) ([][]string, error) {
	content, err := fs.ReadFile(regionSeed, file)
	if err != nil {
		return nil, err
	}
	reader := csv.NewReader(strings.NewReader(string(content)))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) < 1 {
		return nil, fmt.Errorf("region seed file %q has no header", file)
	}
	return records[1:], nil
}

func loadRegionSeed() ([]models.Province, []models.AdministrativeCity, error) {
	provinceRows, err := readRegionCSV("data/provinces.csv")
	if err != nil {
		return nil, nil, err
	}
	cityRows, err := readRegionCSV("data/cities.csv")
	if err != nil {
		return nil, nil, err
	}

	provinces := make([]models.Province, 0, len(provinceRows))
	for _, row := range provinceRows {
		if len(row) != 2 || row[0] == "" || row[1] == "" {
			return nil, nil, fmt.Errorf("invalid province seed row: %v", row)
		}
		provinces = append(provinces, models.Province{ID: row[0], Name: row[1]})
	}

	cities := make([]models.AdministrativeCity, 0, len(cityRows))
	for _, row := range cityRows {
		if len(row) != 3 || row[0] == "" || row[1] == "" || row[2] == "" {
			return nil, nil, fmt.Errorf("invalid city seed row: %v", row)
		}
		cityType := "kabupaten"
		if strings.HasPrefix(row[2], "Kota ") {
			cityType = "kota"
		}
		cities = append(cities, models.AdministrativeCity{
			ID: row[0], ProvinceID: row[1], Name: row[2], Type: cityType,
		})
	}
	return provinces, cities, nil
}

func (s *Store) seedMemoryRegions() error {
	provinces, cities, err := loadRegionSeed()
	if err != nil {
		return err
	}
	for _, province := range provinces {
		s.memory.Provinces[province.ID] = province
	}
	for _, city := range cities {
		s.memory.Cities[city.ID] = city
	}
	return nil
}

func (s *Store) seedDatabaseRegions() error {
	provinces, cities, err := loadRegionSeed()
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var provinceQuery strings.Builder
	provinceQuery.WriteString(`INSERT INTO provinces (id, name) VALUES `)
	provinceArgs := make([]interface{}, 0, len(provinces)*2)
	for i, province := range provinces {
		if i > 0 {
			provinceQuery.WriteByte(',')
		}
		fmt.Fprintf(&provinceQuery, "($%d,$%d)", i*2+1, i*2+2)
		provinceArgs = append(provinceArgs, province.ID, province.Name)
	}
	provinceQuery.WriteString(` ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`)
	if _, err := tx.Exec(provinceQuery.String(), provinceArgs...); err != nil {
		return err
	}

	var cityQuery strings.Builder
	cityQuery.WriteString(`INSERT INTO cities (id, province_id, name, city_type) VALUES `)
	cityArgs := make([]interface{}, 0, len(cities)*4)
	for i, city := range cities {
		if i > 0 {
			cityQuery.WriteByte(',')
		}
		offset := i*4 + 1
		fmt.Fprintf(&cityQuery, "($%d,$%d,$%d,$%d)", offset, offset+1, offset+2, offset+3)
		cityArgs = append(cityArgs, city.ID, city.ProvinceID, city.Name, city.Type)
	}
	cityQuery.WriteString(` ON CONFLICT (id) DO UPDATE SET province_id = EXCLUDED.province_id,
		name = EXCLUDED.name, city_type = EXCLUDED.city_type`)
	if _, err := tx.Exec(cityQuery.String(), cityArgs...); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListProvinces() ([]models.Province, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		result := make([]models.Province, 0, len(s.memory.Provinces))
		for _, province := range s.memory.Provinces {
			result = append(result, province)
		}
		sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
		return result, nil
	}

	rows, err := s.db.Query(`SELECT id, name FROM provinces ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]models.Province, 0)
	for rows.Next() {
		var province models.Province
		if err := rows.Scan(&province.ID, &province.Name); err != nil {
			return nil, err
		}
		result = append(result, province)
	}
	return result, rows.Err()
}

func (s *Store) GetProvinceByID(id string) (*models.Province, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		province, ok := s.memory.Provinces[id]
		if !ok {
			return nil, ErrRegionNotFound
		}
		return &province, nil
	}
	province := &models.Province{}
	if err := s.db.QueryRow(`SELECT id, name FROM provinces WHERE id = $1`, id).
		Scan(&province.ID, &province.Name); err != nil {
		return nil, err
	}
	return province, nil
}

func (s *Store) ListCities(provinceID string) ([]models.AdministrativeCity, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		result := make([]models.AdministrativeCity, 0)
		for _, city := range s.memory.Cities {
			if provinceID == "" || city.ProvinceID == provinceID {
				result = append(result, city)
			}
		}
		sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
		return result, nil
	}

	query := `SELECT id, province_id, name, city_type FROM cities`
	if provinceID != "" {
		query += ` WHERE province_id = $1 ORDER BY id`
	} else {
		query += ` ORDER BY id`
	}
	var rows *sql.Rows
	var rowsErr error
	if provinceID != "" {
		rows, rowsErr = s.db.Query(query, provinceID)
	} else {
		rows, rowsErr = s.db.Query(query)
	}
	if rowsErr != nil {
		return nil, rowsErr
	}
	defer rows.Close()
	result := make([]models.AdministrativeCity, 0)
	for rows.Next() {
		var city models.AdministrativeCity
		if err := rows.Scan(&city.ID, &city.ProvinceID, &city.Name, &city.Type); err != nil {
			return nil, err
		}
		result = append(result, city)
	}
	return result, rows.Err()
}

func (s *Store) GetCityByID(id string) (*models.AdministrativeCity, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		city, ok := s.memory.Cities[id]
		if !ok {
			return nil, ErrRegionNotFound
		}
		return &city, nil
	}
	city := &models.AdministrativeCity{}
	if err := s.db.QueryRow(`SELECT id, province_id, name, city_type FROM cities WHERE id = $1`, id).
		Scan(&city.ID, &city.ProvinceID, &city.Name, &city.Type); err != nil {
		return nil, err
	}
	return city, nil
}
