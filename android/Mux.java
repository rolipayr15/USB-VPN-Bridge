package usb.bridge;

import java.io.*;
import java.net.*;
import java.util.concurrent.*;

// Each authenticated TLS connection carries independent SOCKS byte streams.
// Header: uint32 stream ID, uint16 operation (or payload length + 4).
final class Mux {
    static final int OPEN=0, FIN=1, RESET=2, CREDIT=3, PING=4, MAX=16378;
    private final ConcurrentHashMap<Integer,Stream> streams=new ConcurrentHashMap<>();
    private final DataOutputStream wire;
    private final Socket socket;
    Mux(Socket socket,DataOutputStream out){this.socket=socket;wire=out;}
    private final byte[] frame=new byte[MAX+6];
    private synchronized void send(int id,int op,byte[] b,int off,int len) throws IOException {

        for(int i=0;i<4;i++) frame[i]=(byte)(id>>>(24-i*8));
        frame[4]=(byte)((op+len)>>>8);
        frame[5]=(byte)(op+len);
        if(len>0) System.arraycopy(b,off,frame,6,len);
        try {wire.write(frame,0,len+6);} catch(IOException e){socket.close();throw e;}
    }
    void signal(int id,int op) throws IOException {send(id,op,null,0,0);}
    void run(DataInputStream in,Relay relay) throws IOException {
        socket.setSoTimeout(20000);
        try {
            while(true){
                int id=in.readInt(), op=in.readUnsignedShort();
                if(op>MAX+PING) throw new IOException("MUX length");
                if(id==0 && op==PING){signal(0,PING);continue;}
                if(op==OPEN){
                    Stream s=new Stream(id);
                    if(id==0 || streams.putIfAbsent(id,s)!=null) throw new IOException("MUX id");
                    relay.worker(s);
                    continue;
                }
                byte[] b=new byte[Math.max(0,op-PING)];
                in.readFully(b);
                Stream s=streams.get(id);
                if(s==null) continue;
                if(op==RESET){s.abort();continue;}
                if(op==CREDIT){
                    if(s.window.availablePermits()<=8) s.window.release(8);
                } else if(op==PING || !s.queue.offer(b)) s.close();
            }
        } finally {
            for(Stream s:streams.values()) s.abort();
        }
    }
    final class Stream extends Socket {
        final int id;
        final Semaphore window=new Semaphore(16);
        final BlockingQueue<byte[]> queue=new ArrayBlockingQueue<>(17);
        volatile int timeout;
        volatile boolean closed;
        volatile Socket target;
        Stream(int id){this.id=id;}
        public int getPort(){return id;}
        public void setTcpNoDelay(boolean value){}
        public void setSoTimeout(int ms){timeout=ms;}
        public boolean isClosed(){return closed;}
        public void shutdownOutput() throws IOException {if(!closed)signal(id,FIN);}
        void abort(){
            closed=true;
            streams.remove(id,this);
            queue.clear();
            queue.offer(new byte[0]);
            window.release();
            Socket r=target;
            if(r!=null) try{r.close();}catch(IOException ignored){}
        }
        public void close() throws IOException {
            if(!closed){abort();signal(id,RESET);}
        }
        public InputStream getInputStream(){
            return new InputStream(){
                byte[] buf;
                int pos, consumed;
                public int read() throws IOException {
                    byte[] one=new byte[1];
                    return read(one,0,1)<0?-1:one[0]&255;
                }
                public int read(byte[] b,int off,int len) throws IOException {
                    if(len==0)return 0;
                    if(closed)throw new SocketException("MUX closed");
                    if(buf==null){
                        try {buf=timeout==0?queue.take():queue.poll(timeout,TimeUnit.MILLISECONDS);}
                        catch(InterruptedException e){throw new InterruptedIOException();}
                        if(buf==null) throw new SocketTimeoutException();
                        pos=0;
                    }
                    if(buf.length==0)return -1;
                    int n=Math.min(len,buf.length-pos);
                    System.arraycopy(buf,pos,b,off,n);
                    pos+=n;
                    if(pos==buf.length){buf=null;if(++consumed%8==0)signal(id,CREDIT);}
                    return n;
                }
            };
        }
        public OutputStream getOutputStream(){
            return new OutputStream(){
                public void write(int v) throws IOException {write(new byte[]{(byte)v});}
                public void write(byte[] b,int off,int len) throws IOException {
                    while(len>0){
                        try {if(!window.tryAcquire(30,TimeUnit.SECONDS))throw new SocketTimeoutException();}
                        catch(InterruptedException e){throw new InterruptedIOException();}
                        if(closed)throw new SocketException("MUX closed");
                        int n=Math.min(len,MAX);
                        send(id,PING,b,off,n);
                        off+=n;len-=n;
                    }
                }
            };
        }
    }
}
