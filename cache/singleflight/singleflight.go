package singleflight

import "sync"

//call 代表正在进行中、或者已经结束的某次请求
type call struct {
	wg  sync.WaitGroup //让后来者阻塞等待的计数器
	val interface{}    //存放最终拿到的结果
	err error          //存放出现的错误
}

//是singleflight的主数据结构，管理不同的key对应的请求call
type Group struct {
	mu sync.Mutex       //保护m的并发读写安全
	m  map[string]*call //记录当前正在执行的请求key->*call
}

//接收一个key 和一个真实干活的fn
//保证同一时刻，针对同一个key,无论Do被并发调用几次，fn只执行一次
func (g *Group) Do(key string, fn func() (interface{}, error)) (interface{}, error) {
	g.mu.Lock()

	//给请求建立空间
	if g.m == nil {
		g.m = make(map[string]*call)
	}

	//如果key已经有call请求
	if c, ok := g.m[key]; ok {
		g.mu.Unlock() //查询其他key
		c.wg.Wait()   //
		return c.val, c.err
	}

	//key没有请求
	c := new(call)
	c.wg.Add(1)
	g.m[key] = c
	g.mu.Unlock()

	//
	c.val, c.err = fn()
	c.wg.Done()

	g.mu.Lock()
	delete(g.m,key)
	g.mu.Unlock()

	return c.val,c.err
}
