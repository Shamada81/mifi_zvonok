import { BrowserRouter, Route, Routes } from 'react-router-dom'
import { observer } from 'mobx-react-lite'
import { meetingStore } from './stores/meetingStore'
import { JoinScreen } from './components/JoinScreen'
import { MeetingView } from './components/MeetingView'

const AppRoutes = observer(function AppRoutes() {
  if (meetingStore.phase === 'meeting') {
    return <MeetingView />
  }
  return (
    <Routes>
      <Route path="/" element={<JoinScreen />} />
      <Route path="/room/:roomId" element={<JoinScreen />} />
    </Routes>
  )
})

export default observer(function App() {
  return (
    <BrowserRouter>
      <AppRoutes />
    </BrowserRouter>
  )
})
