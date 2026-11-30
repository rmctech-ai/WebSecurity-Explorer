package main

import (
	"fmt"
	"sync"
	"time"
)

func worker(id int, jobs <-chan int, results chan<- string, wg *sync.WaitGroup) {
	defer wg.Done()
	for j := range jobs {
		results <- fmt.Sprintf("worker %d did job %d", id, j)
	}
}

func main() {
	ch := make(chan string)
	go func() { ch <- "ping" }()
	fmt.Println(<-ch)
	buf := make(chan int, 3)
	buf <- 1
	buf <- 2
	fmt.Println(len(buf), cap(buf))
	close(buf)
	for v := range buf {
		fmt.Println("got", v)
	}
	v, ok := <-buf
	fmt.Println(v, ok)

	jobs := make(chan int, 10)
	results := make(chan string, 10)
	var wg sync.WaitGroup
	for w := 1; w <= 3; w++ {
		wg.Add(1)
		go worker(w, jobs, results, &wg)
	}
	for j := 1; j <= 6; j++ {
		jobs <- j
	}
	close(jobs)
	wg.Wait()
	close(results)
	count := 0
	for range results {
		count++
	}
	fmt.Println("results:", count)

	var mu sync.Mutex
	total := 0
	var wg2 sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			mu.Lock()
			total++
			mu.Unlock()
		}()
	}
	wg2.Wait()
	fmt.Println("total", total)

	timeout := time.After(50 * time.Millisecond)
	slow := make(chan string)
	go func() {
		time.Sleep(200 * time.Millisecond)
		slow <- "late"
	}()
	select {
	case m := <-slow:
		fmt.Println(m)
	case <-timeout:
		fmt.Println("timed out")
	}
	done := make(chan bool)
	go func() {
		time.Sleep(10 * time.Millisecond)
		done <- true
	}()
	<-done
	fmt.Println(time.Duration(1500)*time.Millisecond, 2*time.Second, 90*time.Minute)
	var wg3 sync.WaitGroup
	res := make([]int, 3)
	for i := range 3 {
		wg3.Add(1)
		go func() { defer wg3.Done(); res[i] = i * i }()
	}
	wg3.Wait()
	fmt.Println(res)
}
