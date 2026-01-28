package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

func fetchHtml(url string) *html.Node {
	client := http.Client{Timeout: time.Second * 5}
	resp, err := client.Get(url)

	if err != nil {
		log.Fatalf("Error fetching url: %s", err)
	}
	defer resp.Body.Close()

	htmlNode, htmlErr := html.Parse(resp.Body)
	if htmlErr != nil {
		log.Fatalf("Error parsing html: %s", err)
	}
	return htmlNode
}

func extractUrlsFromHtml(node *html.Node, baseUrl string) []string {
	urls := []string{}

	if node == nil || (node.Type != html.ElementNode && node.Type != html.DocumentNode) {
		return urls
	}

	if node.Data == "a" {
		for _, att := range node.Attr {
			if att.Key == "href" {
				if strings.HasPrefix(att.Val, "https") {
					url := att.Val
					if !strings.HasSuffix(url, "/") {
						url += "/"
					}
					urls = append(urls, url)
				} else if strings.HasPrefix(att.Val, "/") && !strings.HasPrefix(att.Val, "/#") {
					url, err := url.JoinPath(baseUrl, att.Val)
					if err == nil {
						if !strings.HasSuffix(url, "/") {
							url += "/"
						}
						urls = append(urls, url)
					}
				}
			}
		}
	}

	for n := range node.ChildNodes() {
		u := extractUrlsFromHtml(n, baseUrl)
		urls = append(urls, u...)
	}

	return urls
}

func crawUrl(url string) []string {
	html := fetchHtml(url)
	urls := extractUrlsFromHtml(html, url)

	return urls
}

type FoundUrls struct {
	Src  string
	Urls []string
}

func main() {
	if len(os.Args) < 2 {
		log.Fatalln("No urls provided!")
	}

	urls := os.Args[1:]

	var wg = &sync.WaitGroup{}
	semaphore := make(chan struct{}, 5)
	visited := sync.Map{}

	resultsCh := make(chan FoundUrls, len(urls))

	for _, url := range urls {
		capturedUrl := url
		wg.Go(func() {
			semaphore <- struct{}{}
			start := time.Now()
			defer func() { <-semaphore }()

			hasVisited, exists := visited.Load(capturedUrl)
			visited.Store(capturedUrl, true)

			if exists && hasVisited.(bool) {
				fmt.Printf("Skipping url: %s in %s\n", capturedUrl, time.Since(start))
				return
			}

			urls := crawUrl(capturedUrl)

			resultsCh <- FoundUrls{
				Src:  capturedUrl,
				Urls: urls,
			}

			fmt.Printf("Fetched %d urls from: %s in %s\n", len(urls), capturedUrl, time.Since(start))
		})
	}

	go func() {
		wg.Wait()
		close(resultsCh)
	}()

	var resultStr strings.Builder
	for u := range resultsCh {
		fmt.Fprintf(&resultStr, "%s\n", u.Src)

		for idx, line := range u.Urls {
			fmt.Fprintf(&resultStr, "\t[%d]: %s\n", idx, line)
		}
		resultStr.WriteString("\n")
	}

	writeErr := os.WriteFile("results.txt", []byte(resultStr.String()), 0644)

	if writeErr != nil {
		log.Fatalf("Error while writing the results: %s\n", writeErr)
	}

	fmt.Println("Written results into results.txt")

}
