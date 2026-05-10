package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	reSid     = regexp.MustCompile(`sid='([^']+)'`)
	reCode    = regexp.MustCompile(`error:(\d+)[,} ]`)
	reMethod  = regexp.MustCompile(`storeException\("([^"]+)"`)
	version   = "dev"
	buildDate = "unknown"
	buildUser = "unknown"
)

type ErrorKey struct {
	Code   int
	Method string
}

func main() {
	orsFlag := flag.String("ors", "1", "ORS інстанси: 1,2,3 або 4")
	outputFile := flag.String("output", "/etc/zabbix/scripts/api-errors.txt", "шлях до вихідного файлу")
	prometheus := flag.Bool("prometheus", false, "вивід у форматі Prometheus textfile")
	showVersion := flag.Bool("v", false, "показати версію та вийти")
	showVersionLong := flag.Bool("version", false, "показати версію та вийти")

	name := filepath.Base(os.Args[0])

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "%s v%s (built %s by %s)\n\n", name, version, buildDate, buildUser)
		fmt.Fprintf(os.Stderr, "Використання: %s [опції]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Програма рахує помилки (400,500,404 тощо) в логах ORS за сьогодні.\n")
		fmt.Fprintf(os.Stderr, "Виводить результат у вказаний файл.\n\n")
		fmt.Fprintf(os.Stderr, "Опції:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nПриклад:\n")
		fmt.Fprintf(os.Stderr, "  %s -ors=3 -output=/tmp/errors.txt\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  -v, -version   показати версію програми\n")
	}

	flag.Parse()

	if *showVersion || *showVersionLong {
		fmt.Fprintf(os.Stderr, "%s v%s (built %s by %s)\n\n", name, version, buildDate, buildUser)
		os.Exit(0)
	}

	//log.Printf("Параметри: ORS=%s, output=%s, prometheus=%v", *orsFlag, *outputFile, *prometheus)

	var logDirs []string
	switch *orsFlag {
	case "all":
		logDirs = []string{"/opt/gcti/logs/ORS1", "/opt/gcti/logs/ORS2", "/opt/gcti/logs/ORS3", "/opt/gcti/logs/ORS4"}
	default:
		parts := strings.Split(*orsFlag, ",")
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				logDirs = append(logDirs, fmt.Sprintf("/opt/gcti/logs/ORS%s", p))
			}
		}
	}

	if len(logDirs) == 0 {
		//use local directory for testing if no dirs specified
		logDirs = []string{"."}
		//log.Fatal("Не вказано директорій (-ors=...)")
	}

	errorStats := make(map[ErrorKey]int)

	errorStats[ErrorKey{Code: 8, Method: "Entry1"}] = 0
	errorStats[ErrorKey{Code: 13, Method: "Entry1"}] = 0
	errorStats[ErrorKey{Code: 100, Method: "BeginParallel1"}] = 0
	errorStats[ErrorKey{Code: 100, Method: "Mssg_agent_busy_chat01"}] = 0
	errorStats[ErrorKey{Code: 100, Method: "Mssg_agent_busy_chat02"}] = 0
	errorStats[ErrorKey{Code: 400, Method: "MWHTTPRest_CheckBlocks"}] = 0
	errorStats[ErrorKey{Code: 400, Method: "MWHTTPRest_GetConsultant"}] = 0
	errorStats[ErrorKey{Code: 400, Method: "MWHTTPRest_GetCustomerMigrationStatus"}] = 0
	errorStats[ErrorKey{Code: 400, Method: "MWHTTPRest_GetCustomerName"}] = 0
	errorStats[ErrorKey{Code: 400, Method: "MWHTTPRest_GetHooligan"}] = 0
	errorStats[ErrorKey{Code: 400, Method: "MWHTTPRest_GetLanguage"}] = 0
	errorStats[ErrorKey{Code: 404, Method: "HTTPRest2_get_attr"}] = 0
	errorStats[ErrorKey{Code: 404, Method: "HTTPRest3_geGroupTT"}] = 0
	errorStats[ErrorKey{Code: 404, Method: "HTTPRest5_gelngTT"}] = 0
	errorStats[ErrorKey{Code: 421, Method: "MWHTTPRest_CreateInteractionEvent"}] = 0
	errorStats[ErrorKey{Code: 500, Method: "HTTPRest2_get_attr"}] = 0
	errorStats[ErrorKey{Code: 500, Method: "HTTPRest7_get_avr_sum"}] = 0
	errorStats[ErrorKey{Code: 500, Method: "BeginParllel"}] = 0
	errorStats[ErrorKey{Code: 500, Method: "Start_Check_Bot_Routing"}] = 0
	errorStats[ErrorKey{Code: 500, Method: "MWHTTPRest_GetServiceStatus_Active"}] = 0

	var mu sync.Mutex
	var wg sync.WaitGroup

	today := time.Now().Format("20060102")

	for _, logDir := range logDirs {
		pattern := filepath.Join(logDir, fmt.Sprintf("ORS*.%s_*.log", today))
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			continue
		}

		for _, fname := range files {
			wg.Add(1)
			go func(filename string) {
				defer wg.Done()

				f, err := os.Open(filename)
				if err != nil {
					return
				}
				defer f.Close()

				localStats := make(map[ErrorKey]int)

				var lastSid string
				var lastCode int
				var rowsAfterError int

				scanner := bufio.NewScanner(f)
				for scanner.Scan() {
					line := scanner.Text()
					trimmed := strings.TrimSpace(line)

					// Виявлення помилки
					if strings.Contains(trimmed, `ERROR: ({data:{`) &&
						strings.Contains(trimmed, `error:`) &&
						strings.Contains(trimmed, `requestid:`) {

						sid := extractSid(line)
						code := extractErrorCode(line)
						if sid == "" || code == 0 {
							continue
						}

						lastSid = sid
						lastCode = code
						rowsAfterError = 0
						continue
					}

					// Виявлення storeException
					if lastSid != "" &&
						strings.Contains(trimmed, `storeException("`) &&
						strings.Contains(trimmed, `", _event);`) {

						method := extractMethod(line)
						if method == "" {
							continue
						}

						key := ErrorKey{Code: lastCode, Method: method}
						localStats[key]++

						rowsAfterError = 0
						continue
					}

					// Захист від зависання стану
					if lastSid != "" {
						rowsAfterError++
						if rowsAfterError > 10 {
							lastSid = ""
							lastCode = 0
							rowsAfterError = 0
						}
					}
				}

				mu.Lock()
				for k, v := range localStats {
					errorStats[k] += v
				}
				mu.Unlock()
			}(fname)
		}
	}

	wg.Wait()

	// Запис результату
	out, err := os.Create(*outputFile)
	if err != nil {
		log.Fatalf("Не можу створити файл: %v", err)
	}
	defer out.Close()

	if *prometheus {
		// Prometheus-формат
		for k, cnt := range errorStats {
			fmt.Fprintf(out, "api_http_errors_total{code=\"%d\", method=\"%s\", ors=\"%s\"} %d\n",
				k.Code, k.Method, *orsFlag, cnt)
		}
	} else {
		// Людський формат для Dependent items
		fmt.Fprintln(out, "---------------------------------")
		// fmt.Fprintf(out, "ORS instances: %s\n", *orsFlag)
		fmt.Fprintln(out, "")

		// Сортування для стабільності
		keys := make([]ErrorKey, 0, len(errorStats))
		for k := range errorStats {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].Code != keys[j].Code {
				return keys[i].Code < keys[j].Code
			}
			return keys[i].Method < keys[j].Method
		})

		for _, k := range keys {
			fmt.Fprintf(out, "%-5d %-50s %d\n", k.Code, k.Method, errorStats[k])
		}
	}

	fmt.Println("Помилки пораховано. Результат у:", *outputFile)
}

func extractSid(line string) string {
	if m := reSid.FindStringSubmatch(line); len(m) > 1 {
		return m[1]
	}
	return ""
}

func extractErrorCode(line string) int {
	if m := reCode.FindStringSubmatch(line); len(m) > 1 {
		code, _ := strconv.Atoi(m[1])
		return code
	}
	return 0
}

func extractMethod(line string) string {
	if m := reMethod.FindStringSubmatch(line); len(m) > 1 {
		return m[1]
	}
	return ""
}
