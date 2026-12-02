// 实现核心的HTTP处理逻辑，实现go标准库的http.handler接口
package cache

import (
	pb "DistributedCache/cache/cachepb" 
	"DistributedCache/cache/consistenthash"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"google.golang.org/protobuf/proto" 
)

const (
	defaultBasePath = "/_geecache"
	defaultReplicas = 50 //默认机器的虚拟节点个数
)

type httpGetter struct {
	baseURL string // 目标节点的基地址，例如 "http://localhost:8002/_geecache/"
}

// 承载节点间HTTP通信的核心服务
type HTTPPool struct {
	self        string     //自己的地址
	basePath    string     //节点通信的前缀 _/geecache
	mu          sync.Mutex //保护peers和getter的并发安全
	peers       *consistenthash.Map
	httpGetters map[string]*httpGetter //节点地址->客户端
}

// 初始化服务池
func NewHTTPPool(self string) *HTTPPool {
	return &HTTPPool{
		self:     self,
		basePath: defaultBasePath,
	}
}

// 打印带有节点身份标识的日志
func (p *HTTPPool) Log(format string, v ...interface{}) {
	log.Printf("[Server %s] %s", p.self, fmt.Sprintf(format, v...))
}

// 实现handler接口，负责拦截并处理所有外部发来的HTTP缓存请求
func (p *HTTPPool) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	//检查:路径以basePath开头
	if !strings.HasPrefix(r.URL.Path, p.basePath) {
		panic("HTTPPool serving unexppected path: " + r.URL.Path)
	}
	p.Log("%s %s", r.Method, r.URL.Path)

	//约定访问格式/<basepath>/<groupname>/<key>
	parts := strings.SplitN(r.URL.Path[len(p.basePath):], "/", 2)
	if len(parts) != 2 {
		http.Error(w, "bad request:path must be /<basepath>/<groupname>/<key>", http.StatusBadRequest)
		return
	}

	groupName := parts[0]
	key := parts[1]

	//找缓存组
	group := GetGroup(groupName)
	if group == nil {
		http.Error(w, "no such group:"+groupName, http.StatusNotFound)
		return
	}

	//group.Get(key) 捞取数据
	view, err := group.Get(key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	//用proto.Marshal将数据打包成Protobuf二进制流再返回
	body,err := proto.Marshal(&pb.Response{Value: view.ByteSlice()})
	if err != nil{
		http.Error(w,err.Error(),http.StatusInternalServerError)
		return
	}

	//将缓存字节数据写入响应体返回
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(body)
}

// Set实例化一致性哈希算法，将节点添加到环
// 传进机器地址
func (p *HTTPPool) Set(peers ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	//创建哈希环
	p.peers = consistenthash.New(defaultReplicas, nil)

	//添加all节点
	p.peers.Add(peers...)

	//创建节点对客户端的map
	p.httpGetters = make(map[string]*httpGetter, len(peers))

	//为每一个peer生成一个客户端地址
	for _, peer := range peers {
		p.httpGetters[peer] = &httpGetter{baseURL: peer + p.basePath}
	}
}

// 通过一致性哈希选择节点，返回客户端
func (p *HTTPPool) PickPeer(key string) (PeerGetter, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	//如果选出节点不为空且不是当前节点自己,去对应客户端远程拉取
	if peer := p.peers.Get(key); peer != "" && peer != p.self {
		p.Log("Pick peer %s", peer)
		return p.httpGetters[peer], true
	}
	return nil, false
}

// 确保*HTTPPool实现了PeerPicker接口
var _ PeerPicker = (*HTTPPool)(nil)

// Get实现PeerGetter接口:发送Get请求获取缓存字节流
//接收...，并用proto.Unmarshal解码响应
func (h *httpGetter) Get(in *pb.Request,out *pb.Response) error {
	//对参数进行URL编码,防止key中含有特殊字符导致解析错误
	u := fmt.Sprintf("%v%v/%v", h.baseURL, url.QueryEscape(in.GetGroup()), url.QueryEscape(in.GetKey()))

	res, err := http.Get(u)
	if err != nil {
		return err
	}

	//无res不执行
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned:%v", res.Status)
	}

	bytes, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("reading response body: %v", err)
	}

	//将收到的二进制字节流还原回 out (*pb.Response) 结构体
	if err = proto.Unmarshal(bytes,out);err!= nil{
		return fmt.Errorf("decoding response body: %v", err)
	}
	return nil

}

// 确保*httpGetter 完整实现Getter接口
var _ PeerGetter = (*httpGetter)(nil)
