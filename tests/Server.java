import java.net.*;
import usb.bridge.Relay;
class Server {
    public static void main(String[] args) throws Exception {
        new Relay("12345678",new Relay.Route(){
            public void bind(Socket s) {}
            public void bind(DatagramSocket s) {}
            public InetAddress resolve(String name) throws UnknownHostException {return InetAddress.getByName(name);}
        });
    }
}
