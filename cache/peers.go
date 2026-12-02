package cache

import pb "DistributedCache/cache/cachepb"

//节点选择器：根据传入的key选择对应的远程节点
type PeerPicker interface{
	//根据传入的key选择对应的远程节点
	PickPeer(key string) (peer PeerGetter,ok bool)
}

//PeerGetter 接口 对应一个远程节点的客户端，用于从该节点查询缓存数据,
//使用Protobuf结构体通信
type PeerGetter interface{
	Get(in *pb.Request,out *pb.Response) error
}