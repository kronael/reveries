#!/usr/bin/perl
# A whole Reveries plugin, in core Perl. Run it, then add its URL to
# reveries.config.yml under pluginManager.plugins as `- url: http://...`.
use strict;
use warnings;
use IO::Socket::INET;
use IPC::Open2;

my $PLUGIN = '{"name":"dominantColour","version":"1.0.0","apiVersion":"1.0",'
  . '"capabilities":[{"name":"dominantColour","hooks":["extractor","database"],'
  . '"entrySuffix":"dominant-colour.json","mediaTypes":["image","rawImage"],'
  . '"fields":[{"from":"rgb","to":"plugin.dominantColour.rgb"}]}]}';
my $SCHEMA = '{"type":"object","required":["rgb"],"properties":{"rgb":'
  . '{"type":"array","minItems":3,"maxItems":3,"items":{"type":"integer"}}}}';

sub dominant {
  my $pid = open2(my $out, my $in, qw(ffmpeg -v quiet -i pipe:0 -vf scale=1:1
    -f rawvideo -pix_fmt rgb24 pipe:1));
  print {$in} $_[0];
  close $in;
  read $out, my $rgb, 3;
  waitpid $pid, 0;
  return sprintf '{"rgb":[%d,%d,%d]}', unpack 'C3', $rgb;
}

my $socket = IO::Socket::INET->new(LocalPort => $ARGV[0] || 3101, Listen => 16,
  ReuseAddr => 1) or die "Cannot listen: $!\n";
while (my $client = $socket->accept) {
  my $request = <$client> // '';
  my $length = 0;
  while (my $header = <$client>) {
    last if $header =~ /^\r?$/;
    $length = $1 if $header =~ /^Content-Length:\s*(\d+)/i;
  }
  read $client, my $body, $length if $length;
  my $reply = $request =~ m{^GET /plugin\.json}        ? $PLUGIN
            : $request =~ m{^GET /extract\.schema\.json} ? $SCHEMA
            : $request =~ m{^GET /(health|ready)}      ? '{"ready":"OK"}'
            : $request =~ m{^POST /extract}           ? dominant($body)
            : undef;
  print {$client} defined $reply
    ? "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n"
      . 'Content-Length: ' . length($reply) . "\r\n\r\n$reply"
    : "HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n";
  close $client;
}
