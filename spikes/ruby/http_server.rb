require 'socket'

class HttpServer
  def initialize(port)
    @server = TCPServer.new(port)
    puts "Serveur démarré sur http://localhost:#{port}"
  end

  def accept_connection
    loop do
      session = @server.accept
      request = session.gets.to_s
      verb, path, _protocol = request.split(' ')

      status, body = Router.new(verb, path).route
      session.print HttpResponse.build(status, body)
      session.close
    end
  end
end

class Router
  def initialize(verb, path)
    @verb = verb
    @path = path
  end

  def route
    if @verb == 'GET' && @path == '/ping'
      ['200 OK', '{"status":"ok"}']
    else
      ['404 Not Found', '']
    end
  end
end

class HttpResponse
  def self.build(status, body)
    "HTTP/1.1 #{status}\r\n" \
    "Content-Type: application/json\r\n" \
    "Content-Length: #{body.bytesize}\r\n" \
    "\r\n" \
    "#{body}"
  end
end

server = HttpServer.new(ENV.fetch('PORT').to_i)
server.accept_connection