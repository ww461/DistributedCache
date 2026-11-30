package cache

//根据传入的key选择对应的远程节点
type PeerPicker interface{
	PickPeer(key string) (peer PeerGetter,ok bool)
}

//PeerGetter 接口 对应一个远程节点的客户端，用于从该节点查询缓存数据
type PeerGetter interface{
	Get(group string,key string)([]byte,error)
}